package tests

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cucumber/godog"
)

// This feature guards the WIRING between the manifests and the plugin, not the
// Go code: the Voice Mobile bug was not a wrong branch, it was a dependency that
// was never installed. A `.feature` is the only place where "the jar reaches the
// volume" and "the token is not in git" can be assertions — the service tests
// cannot see a `deployment.yaml`.
//
// It reads the real manifests from the repository. There is no cluster and no
// Postgres here on purpose: the failure this catches is a diff, not a runtime
// state.

const (
	liveDir     = "../../../deploy/apps/dev/nds-minecraft-server"
	pluginImage = "../../nds-worldmanagement/Dockerfile"
)

func registerDVCSteps(sc *godog.ScenarioContext, w *world) {
	var deployment, dvcConfigMap, pluginDockerfile string

	sc.Step(`^the game server manifests$`, func() error {
		var err error
		if deployment, err = readRepoFile(filepath.Join(liveDir, "deployment.yaml")); err != nil {
			return err
		}
		if dvcConfigMap, err = readRepoFile(filepath.Join(liveDir, "configmap-dvc.yaml")); err != nil {
			return err
		}
		if pluginDockerfile, err = readRepoFile(pluginImage); err != nil {
			return err
		}
		return nil
	})

	// --- the jar reaching the volume ---------------------------------------

	sc.Step(`^the initContainer copies the DVC to "([^"]*)"$`, func(path string) error {
		if !strings.Contains(deployment, path) {
			return fmt.Errorf("deployment does not copy the DVC to %q", path)
		}
		// The copy has to be a `cp` of the image's jar, not a download in the
		// initContainer: the final stage is busybox with no TLS validation story.
		if !strings.Contains(deployment, "cp -L /voicechat-discord.jar") {
			return fmt.Errorf("deployment does not `cp -L /voicechat-discord.jar`")
		}
		return nil
	})

	sc.Step(`^the plugin image brings the DVC at "([^"]*)"$`, func(path string) error {
		if !strings.Contains(pluginDockerfile, path) {
			return fmt.Errorf("plugin Dockerfile does not place the DVC at %q", path)
		}
		// A pinned checksum is what turns "a CDN changed the file" into a red
		// build instead of a broken voice server found by a player.
		if !strings.Contains(pluginDockerfile, "sha256sum -c -") {
			return fmt.Errorf("plugin Dockerfile downloads the DVC without verifying a sha256")
		}
		return nil
	})

	// The server is the product; voice is a feature of it. A missing DVC must
	// degrade to "the bridge is unavailable", never to "the game does not boot".
	sc.Step(`^the initContainer warns instead of failing when the DVC is missing$`, func() error {
		if !strings.Contains(deployment, "WARNING: DVC missing from image") {
			return fmt.Errorf("deployment has no warning path for a missing DVC")
		}
		return nil
	})

	// --- the DVC config ----------------------------------------------------

	sc.Step(`^the initContainer writes the DVC config to "([^"]*)"$`, func(path string) error {
		if !strings.Contains(deployment, path) {
			return fmt.Errorf("deployment does not write the DVC config at %q", path)
		}
		return nil
	})

	sc.Step(`^the DVC template has the marker "([^"]*)"$`, func(marker string) error {
		if !strings.Contains(dvcConfigMap, marker) {
			return fmt.Errorf("DVC config template has no %q marker", marker)
		}
		return nil
	})

	// --- the secret never reaches git --------------------------------------

	sc.Step(`^the manifest reads "([^"]*)" from the Secret "([^"]*)"$`, func(key, secret string) error {
		// Both the key and the secret name must appear near each other; a
		// secretKeyRef with the wrong name is a pod that never starts.
		needle := "key: " + key
		if !strings.Contains(deployment, needle) {
			return fmt.Errorf("deployment does not read the key %q", key)
		}
		if !strings.Contains(deployment, "name: "+secret) {
			return fmt.Errorf("deployment does not read from the secret %q", secret)
		}
		return nil
	})

	sc.Step(`^no manifest contains a Discord bot token$`, func() error {
		// A Discord bot token is `<base64ish>.<6 chars>.<38 chars>`; the
		// placeholder in the template is the only allowed value.
		for name, body := range map[string]string{
			"deployment.yaml":    deployment,
			"configmap-dvc.yaml": dvcConfigMap,
		} {
			for _, line := range strings.Split(body, "\n") {
				trimmed := strings.TrimSpace(line)
				if !strings.HasPrefix(trimmed, "token:") {
					continue
				}
				value := strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "token:")), `"'`)
				if value != "" && value != "__DVC_BOT_TOKEN__" {
					return fmt.Errorf("%s carries a literal bot token", name)
				}
			}
		}
		return nil
	})

	// The pod must boot before the token exists: `optional: true` is what makes
	// "install now, token later" safe.
	sc.Step(`^the Secret key "([^"]*)" is optional in the manifest$`, func(key string) error {
		idx := strings.Index(deployment, "key: "+key)
		if idx < 0 {
			return fmt.Errorf("deployment does not read %q", key)
		}
		// The `optional: true` belongs to the same env entry: look at the block
		// that starts at the key.
		block := deployment[idx:]
		if end := strings.Index(block, "- name:"); end > 0 {
			block = block[:end]
		}
		if !strings.Contains(block, "optional: true") {
			return fmt.Errorf("the %q key is not optional; the pod would not boot without it", key)
		}
		return nil
	})

	// --- one voice server, not two -----------------------------------------

	// PlasmoVoice was loaded next to Simple Voice Chat: two voice servers, both
	// of them speaking the voice protocol, and nothing in the menu using the
	// second. "Which server answers my client" stops being obvious, which is how
	// a mod ends up "not recognised".
	//
	// The removal is DECLARATIVE because the PVC came from a backup: a handwritten
	// `rm` would come back with the next restore, and the volume's history is not
	// in git. The initContainer is the only place that survives a rebuild.
	sc.Step(`^the initContainer removes the PlasmoVoice jars$`, func() error {
		if !strings.Contains(deployment, "PlasmoVoice") {
			return fmt.Errorf("deployment does not remove PlasmoVoice from the volume")
		}
		// A glob and not the literal file name: the backup carried
		// `PlasmoVoice-Paper-2.2.0-beta.2.jar`, and pinning that name would leave
		// the next version behind after an update.
		if !strings.Contains(deployment, "PlasmoVoice*.jar") {
			return fmt.Errorf("deployment does not remove PlasmoVoice jars by glob")
		}
		return nil
	})

	sc.Step(`^the initContainer removes the addon "([^"]*)"$`, func(addon string) error {
		if !strings.Contains(deployment, addon+"*.jar") {
			return fmt.Errorf("deployment does not remove the %s addon", addon)
		}
		return nil
	})
}

func readRepoFile(path string) (string, error) {
	// The suite runs from `apps/minecraft-api/tests`, so the relative path has to
	// resolve from there. Resolve it once so a moved manifest fails loudly.
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", abs, err)
	}
	return string(raw), nil
}
