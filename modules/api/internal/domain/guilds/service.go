// Package guilds plugs the clans into the screen kernel.
package guilds

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Keys the service draws and the database never stores: every list is derived
// per viewer, so the row has no `screen_items` entry to resolve.
const (
	// guildRowPrefix + guild id is one guild of the player hub.
	guildRowPrefix = "guilds.item."
	// inviteRowPrefix + guild id is one pending invitation.
	inviteRowPrefix = "guild_invites.item."
	// memberRowPrefix + player uuid is one member head.
	memberRowPrefix = "guild_members.item."
	// adminRowPrefix + guild id is one row of the admin panel.
	adminRowPrefix = "admin_guilds.item."
	// rankRowPrefix + "<axis>.<guild id>" is one guild in the guild ranking.
	rankRowPrefix = "guild_rank."
	// tagRowPrefix + tag is one selectable display tag.
	tagRowPrefix = "tags.pick."
	// tagColorRowPrefix + palette name is one color of the tag palette.
	tagColorRowPrefix = "tags.color."
	// tagColorButton opens the palette for the tag in use.
	tagColorButton = "tags.color"

	// Head pickers replaced the "type the name in chat" flows. Every screen here
	// draws the online roster (or the member list) as heads, so choosing a
	// person is a click — the same gesture as the Pix.
	//
	// invitePickKey + "<uuid>|<name>" is one online player to invite.
	invitePickKey = "guild_invite_pick.item."
	// coLeaderPickKey + member uuid is one member to promote/demote.
	coLeaderPickKey = "guild_coleader_pick.item."
	// The screen bases. The guild id travels in the slug, like `guild`.
	invitePickBase   = "guild_invite_pick"
	coLeaderPickBase = "guild_coleader_pick"
	kickConfirmBase  = "guild_kick_confirm"
	// Action types.
	actionInvitePicked = "guild_invite_to"
	actionCoLeader     = "guild_coleader_toggle"
	actionKickDo       = "guild_kick_do"
	actionKickAbort    = "guild_kick_abort"

	// Prompt IDs. The creation flow needs two chat lines; the name typed in the
	// first is kept in a draft row because the plugin only sends the prompt id.
	// Invite, kick and co-leader no longer ask in chat: they are head pickers.
	PromptName       = "guild_name"
	PromptTag        = "guild_tag"
	PromptSay        = "guild_say"
	PromptDeactivate = "guild_deactivate"
	PromptRename     = "guild_rename"
	PromptRetag      = "guild_retag"
)

// Limits: what fits an item name and a chat line without wrapping.
const (
	maxNameLength = 24
	maxTagLength  = 5
	maxMessage    = 180
	// chatShown is how many lines the guild card lists. The admin panel reads
	// the same number: enough to moderate, not a wall of text.
	chatShown = 8
	// rankCap caps one ranking page source, the same idea as the scoreboard.
	rankCap = 28
)

// tagPattern is the public look of a tag: 2..5 uppercase letters/digits. Lower
// case is refused on purpose — the tag is printed in brackets on every chat
// line, and "lob" next to "LOB" would read as two different clans.
var tagPattern = regexp.MustCompile(`^[A-Z0-9]{2,5}$`)

// Module plugs guilds into the screen kernel.
type Module struct {
	repo *Repo
	now  func() time.Time
}

// Name is the module id the toggles and the audit journal use.
const Name = "guilds"

// NewModule wires the repository.
func NewModule(repo *Repo) *Module { return &Module{repo: repo, now: time.Now} }

func (*Module) Name() string { return Name }

// HiddenKeys are the seed rows this module owns. The home button disappears
// while the module is off, without deleting anything from the database; the
// other three are the doors that lead to a guild screen, so they go with it.
func HiddenKeys() map[string][]string {
	return map[string][]string{
		"nds":     {"main.guilds"},
		"ndsa":    {"ndsa.guilds"},
		"ranks":   {"ranks.guilds"},
		"profile": {"profile.tags"},
	}
}

func (m *Module) Renderers() map[string]menu.Renderer {
	renderers := map[string]menu.Renderer{
		"guilds":        m.renderGuilds,
		"guild":         m.renderGuild,
		"guild_members": m.renderMembers,
		"guild_invites": m.renderInvites,
		"admin_guilds":  m.renderAdminGuilds,
		"admin_guild":   m.renderAdminGuild,
		// A MESMA lista de membros, com um prefixo diferente só para o
		// "Voltar" saber de onde veio (painel do admin × tela do jogador).
		"admin_guild_members": m.renderMembers,
		"tags":                m.renderTags,
		"tag_colors":          m.renderTagColors,
		// Escolher uma pessoa é uma lista de CABEÇAS, não um nome digitado.
		invitePickBase:   m.renderInvitePick,
		coLeaderPickBase: m.renderCoLeaderPick,
		kickConfirmBase:  m.renderKickConfirm,
	}
	for _, axis := range rankAxes {
		renderers["rank_guild_"+axis] = m.renderRankGuild(axis)
	}
	return renderers
}

/* --------------------------------------------------------------- renderers */

func band(req menu.Request) []int {
	if len(req.Screen0.ListSlots) > 0 {
		return req.Screen0.ListSlots
	}
	return ui.DefaultListSlots(req.Screen0.Size)
}

func noticeSlot(req menu.Request) int {
	slots := band(req)
	if len(slots) == 0 {
		return 22
	}
	return slots[len(slots)/2]
}

func notice(req menu.Request, name string, lines ...string) ui.Item {
	return ui.Item{
		Slot:     noticeSlot(req),
		Key:      "guilds.notice",
		Material: "PAPER",
		Name:     name,
		Lore:     lines,
		Amount:   1,
	}
}

// renderGuilds is the player hub: only the guilds the VIEWER belongs to. The
// controls live in the bottom row, over the seed's glass; a player with no
// guild sees one honest notice instead of an empty grid.
func (m *Module) renderGuilds(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	guilds, err := m.repo.ListForPlayer(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}

	items := []ui.Item{}
	page := ui.PageOf(req.Slug)
	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(guilds), page)
	for i, g := range guilds[start:end] {
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      guildRowPrefix + g.ID,
			Material: "SHIELD",
			Name:     "&f&l" + g.Name,
			Lore: []string{
				"&7Tag: " + tagLabel(g.Tag, g.Color),
				fmt.Sprintf("&7Membros: &f%d", g.Members),
				"",
				"&eClique para abrir.",
			},
			Amount: 1,
		})
	}
	if len(guilds) == 0 {
		items = append(items, notice(req, "Nenhuma guilda ainda",
			"&7Você ainda não está em",
			"&7nenhuma guilda.",
			"",
			"&eCrie a primeira ao lado."))
	}
	items = append(items, ui.Pager(page, pages, "guilds")...)
	items = append(items,
		ui.Item{
			Slot: 46, Key: "guilds.create", Material: "WRITABLE_BOOK",
			Name:   "&a&lCriar guilda",
			Lore:   []string{"&7Escolha um nome e uma tag.", "", "&eClique para criar."},
			Amount: 1,
		},
		ui.Item{
			Slot: 48, Key: "guilds.invites", Material: "PAPER",
			Name:   "&e&lConvites",
			Lore:   []string{"&7Os convites que você recebeu.", "", "&eClique para ver."},
			Amount: 1,
		},
		ui.Item{
			Slot: 50, Key: "guilds.tags", Material: "NAME_TAG",
			Name:   "&b&lTags",
			Lore:   []string{"&7Escolha a tag que aparece", "&7no seu perfil.", "", "&eClique para escolher."},
			Amount: 1,
		},
	)
	return menu.Fragment{Items: items}, nil
}

// renderGuild is one guild. The chat history lives in the Chat item's lore, so
// the player reads the last lines without opening another screen.
func (m *Module) renderGuild(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if errors.Is(err, errs.ErrNotFound) {
		return menu.Fragment{}, nil
	}
	if err != nil {
		return menu.Fragment{}, err
	}
	member, err := m.repo.IsMember(ctx, g.ID, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}
	if !g.Active || (!member && !req.Admin) {
		return menu.Fragment{Items: []ui.Item{notice(req, "Guilda indisponível",
			"&7Esta guilda não está mais", "&7disponível para você.")}}, nil
	}

	owner := canManage(req.Admin, g, req.Player.UUID)
	role, err := m.viewerRole(ctx, req, g)
	if err != nil {
		return menu.Fragment{}, err
	}
	items := []ui.Item{m.guildCard(ctx, g, true)}

	// Convidar é o poder do co-líder; renomear, retagar, inativar e escolher
	// co-líder continuam sendo do dono.
	if canInvite(role) {
		items = append(items, ui.Item{Slot: 46, Key: "guild.invite", Material: "WRITABLE_BOOK",
			Name:   "&a&lConvidar",
			Lore:   []string{"&7Escolha quem está online", "&7para entrar na guilda.", "", "&eClique para convidar."},
			Amount: 1})
	}
	if owner {
		items = append(items,
			ui.Item{Slot: 49, Key: "guild.rename", Material: "NAME_TAG",
				Name:   "&e&lRenomear",
				Lore:   []string{"&7Troca o nome da guilda.", "", "&eClique para trocar."},
				Amount: 1},
			ui.Item{Slot: 50, Key: "guild.retag", Material: "PAPER",
				Name:   "&e&lTrocar tag",
				Lore:   []string{"&7Troca a tag exibida.", "", "&eClique para trocar."},
				Amount: 1},
			ui.Item{Slot: 52, Key: "guild.coleader", Material: "GOLDEN_HELMET",
				Name: "&b&lCo-líder",
				Lore: []string{"&7O co-líder convida gente", "&7e expulsa membros comuns.", "",
					"&eClique para promover ou rebaixar."},
				Amount: 1},
		)
	}
	items = append(items,
		ui.Item{Slot: 47, Key: "guild.members", Material: "PLAYER_HEAD",
			Name:   "&f&lMembros",
			Lore:   []string{"&7Quem faz parte da guilda.", "", "&eClique para ver."},
			Amount: 1},
		ui.Item{Slot: 48, Key: "guild.chat", Material: "WRITABLE_BOOK",
			Name: "&f&lChat",
			Lore: append(m.chatLore(ctx, g.ID), "",
				"&eClique para falar: a mensagem",
				"&eaparece no chat de todos os",
				"&emembros, na hora."),
			Amount: 1},
	)
	if owner {
		if g.Active {
			items = append(items, ui.Item{Slot: 51, Key: "guild.deactivate", Material: "RED_DYE",
				Name:   "&c&lInativar guilda",
				Lore:   []string{"&7Some das listas e do placar,", "&7sem apagar membros nem chat.", "", "&cClique para inativar."},
				Amount: 1})
		} else {
			items = append(items, ui.Item{Slot: 51, Key: "guild.reactivate", Material: "LIME_DYE",
				Name:   "&a&lReativar guilda",
				Lore:   []string{"&7Volta para as listas e", "&7para o placar.", "", "&eClique para reativar."},
				Amount: 1})
		}
	}
	return menu.Fragment{Items: items}, nil
}

// guildCard is the header that represents the guild on the detail and admin
// screens. In the admin screen the name is the guild's, and the lore carries
// the moderation trail (members and recent chat).
func (m *Module) guildCard(ctx context.Context, g Guild, withChat bool) ui.Item {
	lore := []string{
		"&7Tag: " + tagLabel(g.Tag, g.Color),
		"&7Dono: &f" + g.OwnerName,
		fmt.Sprintf("&7Membros: &f%d", g.Members),
	}
	if names, err := m.coLeaderNames(ctx, g.ID); err == nil && len(names) > 0 {
		lore = append(lore, "&7Co-líderes: &f"+strings.Join(names, ", "))
	}
	if !g.Active {
		lore = append(lore, "&cInativa — fora das listas e do placar.")
	}
	if withChat {
		lore = append(lore, "", "&7Chat recente:")
		lore = append(lore, m.chatLore(ctx, g.ID)...)
	}
	return ui.Item{
		Slot: 4, Key: "guild.card", Material: "SHIELD",
		Name: "&f&l" + g.Name, Lore: lore, Amount: 1,
	}
}

// chatLore is the conversation block shared by the player and admin screens.
func (m *Module) chatLore(ctx context.Context, guildID string) []string {
	messages, err := m.repo.Messages(ctx, guildID, chatShown)
	if err != nil {
		return []string{"&8Não foi possível ler o chat."}
	}
	if len(messages) == 0 {
		return []string{"&8Nenhuma mensagem ainda."}
	}
	out := make([]string, 0, len(messages))
	for _, message := range messages {
		out = append(out, "&f"+message.PlayerName+"&7: &f"+message.Body)
	}
	return out
}

func (m *Module) renderMembers(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if errors.Is(err, errs.ErrNotFound) {
		return menu.Fragment{}, nil
	}
	if err != nil {
		return menu.Fragment{}, err
	}
	member, err := m.repo.IsMember(ctx, g.ID, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}
	if !member && !req.Admin {
		return menu.Fragment{Items: []ui.Item{notice(req, "Guilda indisponível",
			"&7Você não é membro desta guilda.")}}, nil
	}
	members, err := m.repo.Members(ctx, g.ID)
	if err != nil {
		return menu.Fragment{}, err
	}
	viewer, err := m.viewerRole(ctx, req, g)
	if err != nil {
		return menu.Fragment{}, err
	}
	start, end, _, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(members), 1)
	items := make([]ui.Item, 0, end-start)
	for i, member := range members[start:end] {
		lore := []string{"&7" + roleLabel(member.Role)}
		if canKick(viewer, member.Role) {
			lore = append(lore, "", "&eClique para expulsar.")
		}
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      memberRowPrefix + member.PlayerUUID,
			Material: "PLAYER_HEAD",
			Name:     "&f&l" + member.PlayerName,
			Lore:     lore,
			Amount:   1,
			Head:     &ui.Head{Name: member.PlayerName, UUID: member.PlayerUUID},
		})
	}
	return menu.Fragment{Items: items}, nil
}

// renderInvitePick is the "convidar" screen: the online roster minus the viewer
// and minus whoever is already in the guild, as HEADS. A member cannot be
// invited again, and the viewer does not invite themselves.
func (m *Module) renderInvitePick(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if errors.Is(err, errs.ErrNotFound) {
		return menu.Fragment{}, nil
	}
	if err != nil {
		return menu.Fragment{}, err
	}
	role, err := m.viewerRole(ctx, req, g)
	if err != nil {
		return menu.Fragment{}, err
	}
	if !g.Active || !canInvite(role) {
		return menu.Fragment{Items: []ui.Item{notice(req, "Sem permissão",
			"&7Só o dono ou um co-líder", "&7convida nesta guilda.")}}, nil
	}
	members, err := m.repo.Members(ctx, g.ID)
	if err != nil {
		return menu.Fragment{}, err
	}
	inGuild := make(map[string]bool, len(members))
	for _, member := range members {
		inGuild[member.PlayerUUID] = true
	}
	slots := band(req)
	seen := make(map[string]bool, len(req.Hearts.Roster))
	items := []ui.Item{}
	for _, player := range req.Hearts.Roster {
		if len(items) >= len(slots) {
			break
		}
		if player.Name == "" {
			continue
		}
		if player.UUID != "" && (player.UUID == req.Player.UUID || inGuild[player.UUID]) {
			continue
		}
		if strings.EqualFold(player.Name, req.Player.Name) || inGuild[player.Name] {
			continue
		}
		if player.UUID != "" {
			if seen[player.UUID] {
				continue
			}
			seen[player.UUID] = true
		}
		items = append(items, ui.Item{
			Slot:     slots[len(items)],
			Key:      invitePickKey + player.UUID + "|" + player.Name,
			Material: "PLAYER_HEAD",
			Name:     "&f" + player.Name,
			Lore: []string{
				"&7Convidar para &f[" + g.Tag + "]&7.",
				"",
				"&eClique para convidar.",
			},
			Amount: 1,
			Head:   &ui.Head{Name: player.Name, UUID: player.UUID},
		})
	}
	if len(items) == 0 {
		items = append(items, notice(req, "Ninguém para convidar",
			"&7Não há outro jogador online", "&7fora da guilda agora."))
	}
	return menu.Fragment{Items: items}, nil
}

// renderCoLeaderPick is the hierarchy screen: the members (minus the owner) as
// heads. One click promotes a plain member and demotes a co-leader, so the same
// list answers "quem é co-líder?" and "quem vira co-líder?".
func (m *Module) renderCoLeaderPick(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if errors.Is(err, errs.ErrNotFound) {
		return menu.Fragment{}, nil
	}
	if err != nil {
		return menu.Fragment{}, err
	}
	if !canManage(req.Admin, g, req.Player.UUID) {
		return menu.Fragment{Items: []ui.Item{notice(req, "Só o dono",
			"&7Só o dono da guilda", "&7escolhe co-líderes.")}}, nil
	}
	if !g.Active {
		return menu.Fragment{Items: []ui.Item{notice(req, "Guilda inativa",
			"&7Reative a guilda para", "&7mexer nos cargos.")}}, nil
	}
	members, err := m.repo.Members(ctx, g.ID)
	if err != nil {
		return menu.Fragment{}, err
	}
	slots := band(req)
	items := []ui.Item{}
	for _, member := range members {
		if len(items) >= len(slots) {
			break
		}
		if member.Role == RoleOwner {
			continue
		}
		lore := []string{"&7" + roleLabel(member.Role)}
		if member.Role == RoleCoLeader {
			lore = append(lore, "", "&eClique para rebaixar a membro.")
		} else {
			lore = append(lore, "", "&eClique para virar co-líder.")
		}
		items = append(items, ui.Item{
			Slot:     slots[len(items)],
			Key:      coLeaderPickKey + member.PlayerUUID,
			Material: "PLAYER_HEAD",
			Name:     "&f&l" + member.PlayerName,
			Lore:     lore,
			Amount:   1,
			Head:     &ui.Head{Name: member.PlayerName, UUID: member.PlayerUUID},
		})
	}
	if len(items) == 0 {
		items = append(items, notice(req, "Ninguém para promover",
			"&7A guilda só tem o dono."))
	}
	return menu.Fragment{Items: items}, nil
}

// renderKickConfirm is the expel confirmation: the target's head and two
// buttons. The confirmation is a click, never a typed name.
func (m *Module) renderKickConfirm(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	guildID, targetUUID, _ := splitConfirmSlug(req.Slug)
	g, err := m.repo.Get(ctx, guildID)
	if errors.Is(err, errs.ErrNotFound) {
		return menu.Fragment{}, nil
	}
	if err != nil {
		return menu.Fragment{}, err
	}
	viewer, err := m.viewerRole(ctx, req, g)
	if err != nil {
		return menu.Fragment{}, err
	}
	target, err := m.repo.MemberByUUID(ctx, g.ID, targetUUID)
	if errors.Is(err, errs.ErrNotFound) {
		return menu.Fragment{Items: []ui.Item{notice(req, "Jogador saiu",
			"&7Ele não está mais na guilda.")}}, nil
	}
	if err != nil {
		return menu.Fragment{}, err
	}
	if !canKick(viewer, target.Role) {
		return menu.Fragment{Items: []ui.Item{notice(req, "Sem permissão",
			"&7Você não pode expulsar", "&7esse membro.")}}, nil
	}
	return menu.Fragment{Items: []ui.Item{
		{
			Slot: 13, Key: kickConfirmBase + ".target", Material: "PLAYER_HEAD",
			Name:   "&f&l" + target.PlayerName,
			Lore:   []string{"&7" + roleLabel(target.Role), "", "&7Expulsar mesmo?"},
			Amount: 1, Head: &ui.Head{Name: target.PlayerName, UUID: target.PlayerUUID},
		},
		{
			Slot: 20, Key: kickConfirmBase + ".do", Material: "RED_DYE",
			Name:   "&c&lExpulsar",
			Lore:   []string{"&7Tira " + target.PlayerName + " da guilda.", "", "&cClique para confirmar."},
			Amount: 1,
		},
		{
			Slot: 24, Key: kickConfirmBase + ".cancel", Material: "BARRIER",
			Name: "&a&lCancelar", Lore: []string{"&7Volta sem expulsar."}, Amount: 1,
		},
	}}, nil
}

func (m *Module) renderInvites(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	invites, err := m.repo.InvitesFor(ctx, req.Player.Name)
	if err != nil {
		return menu.Fragment{}, err
	}
	if len(invites) == 0 {
		return menu.Fragment{Items: []ui.Item{notice(req, "Nenhum convite",
			"&7Quando alguém convidar você,", "&7o convite aparece aqui.")}}, nil
	}
	start, end, _, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(invites), 1)
	items := make([]ui.Item, 0, end-start)
	for i, invite := range invites[start:end] {
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      inviteRowPrefix + invite.GuildID,
			Material: "PAPER",
			Name:     "&f&l" + invite.GuildName,
			Lore: []string{
				"&7Tag: " + tagLabel(invite.GuildTag, invite.GuildColor),
				"&7Convidado por &f" + invite.InvitedBy + "&7.",
				"",
				"&eClique para entrar.",
			},
			Amount: 1,
		})
	}
	return menu.Fragment{Items: items}, nil
}

func (m *Module) renderAdminGuilds(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	guilds, err := m.repo.ListAll(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	if len(guilds) == 0 {
		return menu.Fragment{Items: []ui.Item{notice(req, "Nenhuma guilda ainda",
			"&7Ninguém criou uma guilda.")}}, nil
	}
	start, end, _, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(guilds), 1)
	items := make([]ui.Item, 0, end-start)
	for i, g := range guilds[start:end] {
		status := "&aAtiva"
		if !g.Active {
			status = "&cInativa"
		}
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      adminRowPrefix + g.ID,
			Material: "SHIELD",
			Name:     "&f&l" + g.Name,
			Lore: []string{
				"&7Tag: " + tagLabel(g.Tag, g.Color),
				"&7Dono: &f" + g.OwnerName,
				fmt.Sprintf("&7Membros: &f%d", g.Members),
				"&7Status: " + status,
				"",
				"&eClique para auditar.",
			},
			Amount: 1,
		})
	}
	return menu.Fragment{Items: items}, nil
}

func (m *Module) renderAdminGuild(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if errors.Is(err, errs.ErrNotFound) {
		return menu.Fragment{}, nil
	}
	if err != nil {
		return menu.Fragment{}, err
	}
	items := []ui.Item{m.guildCard(ctx, g, true)}
	items = append(items,
		ui.Item{Slot: 48, Key: "guild.members", Material: "PLAYER_HEAD",
			Name:   "&f&lMembros",
			Lore:   []string{"&7Quem faz parte da guilda.", "", "&eClique para ver."},
			Amount: 1},
	)
	if g.Active {
		items = append(items, ui.Item{Slot: 49, Key: "guild.deactivate", Material: "RED_DYE",
			Name:   "&c&lInativar guilda",
			Lore:   []string{"&7Some das listas e do placar,", "&7sem apagar nada.", "", "&cClique para inativar."},
			Amount: 1})
	} else {
		items = append(items, ui.Item{Slot: 49, Key: "guild.reactivate", Material: "LIME_DYE",
			Name:   "&a&lReativar guilda",
			Lore:   []string{"&7Volta para as listas e", "&7para o placar.", "", "&eClique para reativar."},
			Amount: 1})
	}
	return menu.Fragment{Items: items}, nil
}

// renderTags lists the tags the viewer may show: the tags of their active
// guilds and the tags an admin granted. The chosen one says "em uso", and every
// row wears the color of the GUILD that owns the tag.
func (m *Module) renderTags(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	guilds, err := m.repo.ListForPlayer(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}
	guildTags := make([]string, 0, len(guilds))
	for _, g := range guilds {
		guildTags = append(guildTags, g.Tag)
	}
	adminTags, err := m.repo.AdminTags(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}
	colors, err := m.repo.TagColors(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	seen := map[string]bool{}
	tags := make([]string, 0, len(guildTags)+len(adminTags))
	for _, tag := range append(guildTags, adminTags...) {
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		tags = append(tags, tag)
	}
	current, _, err := m.repo.TagChoice(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}

	slots := ui.ListSlots(req.Screen0.Size, len(tags))
	if len(slots) > len(tags) {
		slots = slots[:len(tags)]
	}
	items := make([]ui.Item, 0, len(tags)+2)
	for i, tag := range tags {
		color := colors[strings.ToUpper(tag)]
		lore := []string{"&7Mostrar " + tagLabel(tag, color) + " &7no seu perfil."}
		if current == tag {
			lore = append(lore, "", "&a✔ em uso")
		} else {
			lore = append(lore, "", "&eClique para usar.")
		}
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      tagRowPrefix + tag,
			Material: "NAME_TAG",
			Name:     tagLabel(tag, color),
			Lore:     lore,
			Amount:   1,
			Glow:     current == tag,
		})
	}
	colorLore := []string{"&7Escolha uma tag primeiro", "&7e depois pinte ela."}
	if current != "" {
		guild, painter, err := m.tagOwner(ctx, req, current)
		if err != nil {
			return menu.Fragment{}, err
		}
		switch {
		case guild.ID == "":
			colorLore = []string{
				"&7Tag de admin é sempre branca:",
				"&7quem pinta uma tag é a",
				"&7guilda dona dela.",
			}
		case painter:
			colorLore = []string{
				"&7Cor da tag da guilda",
				"&f" + guild.Name + "&7: &f" + tagColor(guild.Color).Label,
				"",
				"&eClique para escolher.",
			}
		default:
			colorLore = []string{
				"&7Só o dono ou um co-líder",
				"&7pinta a tag da guilda.",
			}
		}
	}
	items = append(items, ui.Item{
		Slot: 47, Key: tagColorButton, Material: "RED_DYE",
		Name: "&e&lCor da tag", Lore: colorLore, Amount: 1,
	})
	clearLore := []string{"&7Não mostrar nenhuma tag.", "", "&eClique para limpar."}
	if current == "" {
		clearLore = []string{"&7Não mostrar nenhuma tag.", "", "&a✔ em uso"}
	}
	items = append(items, ui.Item{
		Slot: 49, Key: "tags.clear", Material: "BARRIER",
		Name: "Sem tag", Lore: clearLore, Amount: 1,
	})
	if len(tags) == 0 {
		items = append(items, notice(req, "Nenhuma tag ainda",
			"&7Entre em uma guilda ou receba", "&7uma tag do admin."))
	}
	return menu.Fragment{Items: items}, nil
}

// renderTagColors is the palette behind the "Cor da tag" button. It paints the
// tag the viewer is showing, and the color is the GUILD's: a member sees who
// decides, an admin tag explains that it stays white. It is a look of a tag, not
// a second choice of tag.
func (m *Module) renderTagColors(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	tag, _, err := m.repo.TagChoice(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}
	if tag == "" {
		return menu.Fragment{Items: []ui.Item{notice(req, "Nenhuma tag escolhida",
			"&7Volte e escolha uma tag", "&7antes de pintar.")}}, nil
	}
	guild, painter, err := m.tagOwner(ctx, req, tag)
	if err != nil {
		return menu.Fragment{}, err
	}
	if guild.ID == "" {
		return menu.Fragment{Items: []ui.Item{notice(req, "Tag de admin",
			"&7Tag de admin é sempre branca.",
			"&7Quem pinta uma tag é a",
			"&7guilda dona dela.")}}, nil
	}
	if !painter {
		return menu.Fragment{Items: []ui.Item{notice(req, "Sem permissão",
			"&7Só o dono ou um co-líder",
			"&7pinta a tag da guilda.")}}, nil
	}
	current := tagColor(guild.Color)
	slots := ui.ListSlots(req.Screen0.Size, len(tagPalette))
	items := make([]ui.Item, 0, len(tagPalette))
	for i, choice := range tagPalette {
		if i >= len(slots) {
			break
		}
		lore := []string{
			"&7Pintar " + tagLabel(tag, choice.Name) + " &7em &f" + strings.ToLower(choice.Label) + "&7.",
			"",
			"&eClique para usar.",
		}
		if current.Name == choice.Name {
			lore = []string{
				"&7A tag da guilda &f" + guild.Name + "&7 está assim.",
				"",
				"&a✔ em uso",
			}
		}
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      tagColorRowPrefix + choice.Name,
			Material: choice.Dye,
			Name:     "&" + choice.Code + "&l" + choice.Label,
			Lore:     lore,
			Amount:   1,
			Glow:     current.Name == choice.Name,
		})
	}
	return menu.Fragment{Items: items}, nil
}

/* ----------------------------------------------------------------- actions */

func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		"guild_create_ask":     m.askCreate,
		"guild_invite_ask":     m.askInvite,
		"guild_accept":         m.acceptInvite,
		"guild_kick_ask":       m.askKick,
		"guild_coleader_ask":   m.askCoLeader,
		"guild_chat_ask":       m.askSay,
		"guild_deactivate_ask": m.askDeactivate,
		"guild_reactivate":     m.reactivate,
		"guild_rename_ask":     m.askRename,
		"guild_retag_ask":      m.askRetag,
		"tags_choose":          m.chooseTag,
		"tags_color":           m.chooseTagColor,
		actionInvitePicked:     m.invitePicked,
		actionCoLeader:         m.coLeaderToggled,
		actionKickDo:           m.kickConfirmed,
		actionKickAbort:        m.kickAborted,
	}
}

func (m *Module) Prompts() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		PromptName:       m.createFromName,
		PromptTag:        m.createFromTag,
		PromptSay:        m.sayFromText,
		PromptDeactivate: m.deactivateFromText,
		PromptRename:     m.renameFromText,
		PromptRetag:      m.retagFromText,
	}
}

func ask(id, title, text, value string) ui.Result {
	return ui.Result{OK: true, Close: true, Prompt: &ui.Prompt{ID: id, Title: title, Text: text, Value: value}}
}

func denied(message string) ui.Result {
	return ui.Result{OK: false, Message: message}
}

func (m *Module) askCreate(_ context.Context, _ menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	return ask(PromptName, "Nome da guilda", "&eDigite no chat o nome da sua guilda (ou 'cancelar'):", ""), nil, nil
}

// createFromName validates the name and keeps it as a draft for the tag answer.
// A chest has no text field: the two halves of creation are two chat lines.
func (m *Module) createFromName(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	name := cleanText(action.Text)
	if name == "" || strings.EqualFold(name, "cancelar") {
		return ui.Result{OK: true, Message: "&7Nada foi criado."}, nil, nil
	}
	if len([]rune(name)) > maxNameLength {
		return denied(fmt.Sprintf("&cNome longo demais (máximo %d caracteres).", maxNameLength)), nil, nil
	}
	if err := m.repo.SaveDraft(ctx, req.Player.UUID, name); err != nil {
		return ui.Result{}, nil, err
	}
	return ask(PromptTag, "Tag da guilda", fmt.Sprintf(
		"&eAgora digite a tag de &f%s&e no chat: 2 a %d letras MAIÚSCULAS (ou 'cancelar').",
		name, maxTagLength), ""), nil, nil
}

// createFromTag finishes the creation. The draft is read here because the
// prompt id cannot carry the name; a missing draft means the player waited too
// long or never started, and the refusal says to start over.
func (m *Module) createFromTag(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	tag := strings.TrimSpace(action.Text)
	if strings.EqualFold(tag, "cancelar") {
		_ = m.repo.ClearDraft(ctx, req.Player.UUID)
		return ui.Result{OK: true, Message: "&7Nada foi criado."}, nil, nil
	}
	if !tagPattern.MatchString(tag) {
		return denied(fmt.Sprintf("&cTag inválida: use 2 a %d letras MAIÚSCULAS, sem espaços.", maxTagLength)), nil, nil
	}
	name, err := m.repo.DraftName(ctx, req.Player.UUID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if name == "" {
		return denied("&cComece de novo: o nome da guilda se perdeu."), nil, nil
	}
	created, err := m.repo.Create(ctx, name, tag, req.Player.UUID, req.Player.Name)
	if errors.Is(err, ErrTagTaken) {
		return denied("&cEssa tag já está em uso. Escolha outra."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	_ = m.repo.ClearDraft(ctx, req.Player.UUID)

	events := []cqrs.Event{GuildCreated{
		GuildID: created.ID, GuildName: created.Name, Tag: created.Tag,
		OwnerUUID: created.OwnerUUID, OwnerName: created.OwnerName, At: m.now(),
	}}
	rendered, err := req.Render(ctx, "guilds")
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{
		OK:      true,
		Message: fmt.Sprintf("&aGuilda criada: &f%s &7[%s]&a.", created.Name, created.Tag),
		Sound:   ui.SoundCreate,
		Open:    &rendered,
	}, events, nil
}

// askInvite opens the head picker: the inviter chooses an ONLINE player with a
// click. The online roster is what the plugin can offer without a typed name;
// the kernel remembers the roster each player last sent, so the picker also
// works on a guild screen (which does not carry the portrait in its GET).
func (m *Module) askInvite(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if errors.Is(err, errs.ErrNotFound) {
		return denied("&cEssa guilda não existe mais."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	role, err := m.viewerRole(ctx, req, g)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canInvite(role) {
		return denied("&cSó o dono ou um co-líder convida."), nil, nil
	}
	if !g.Active {
		return denied("&cEsta guilda está inativa."), nil, nil
	}
	rendered, err := req.Render(ctx, invitePickBase+":"+g.ID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Open: &rendered}, nil, nil
}

// invitePicked invites the head the inviter clicked. The name is what the
// invitation stores: the person may still be offline when they read it.
func (m *Module) invitePicked(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	targetUUID, targetName, ok := splitPickTarget(action.Ref)
	if !ok {
		return denied("&cJogador inválido."), nil, nil
	}
	g, err := m.repo.Get(ctx, req.Slug)
	if errors.Is(err, errs.ErrNotFound) {
		return denied("&cEssa guilda não existe mais."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	role, err := m.viewerRole(ctx, req, g)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canInvite(role) {
		return denied("&cSó o dono ou um co-líder convida."), nil, nil
	}
	if !g.Active {
		return denied("&cEsta guilda está inativa."), nil, nil
	}
	if targetUUID != "" && targetUUID == req.Player.UUID {
		return denied("&cVocê já está na guilda."), nil, nil
	}
	if strings.EqualFold(targetName, req.Player.Name) {
		return denied("&cVocê já está na guilda."), nil, nil
	}
	if err := m.repo.Invite(ctx, g.ID, targetName, req.Player.Name); err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{GuildInvited{GuildID: g.ID, InvitedName: targetName,
		InvitedBy: req.Player.Name, At: m.now()}}
	rendered, err := req.Render(ctx, "guild:"+g.ID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: fmt.Sprintf("&aConvite enviado para &f%s&a.", targetName),
		Sound: ui.SoundCreate, Open: &rendered}, events, nil
}

func (m *Module) acceptInvite(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	g, err := m.repo.Get(ctx, action.Ref)
	if errors.Is(err, errs.ErrNotFound) {
		return denied("&cEsse convite não existe mais."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !g.Active {
		return denied("&cEsta guilda está inativa."), nil, nil
	}
	tag := "member"
	if g.OwnerUUID == req.Player.UUID {
		tag = "owner"
	}
	if err := m.repo.AddMember(ctx, g.ID, req.Player.UUID, req.Player.Name, tag); err != nil {
		return ui.Result{}, nil, err
	}
	_ = m.repo.DeleteInvite(ctx, g.ID, req.Player.Name)
	events := []cqrs.Event{GuildMemberJoined{GuildID: g.ID, PlayerUUID: req.Player.UUID,
		PlayerName: req.Player.Name, At: m.now()}}
	rendered, err := req.Render(ctx, "guild:"+g.ID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: fmt.Sprintf("&aVocê entrou na guilda &f%s&a.", g.Name),
		Sound: ui.SoundVote, Open: &rendered}, events, nil
}

func (m *Module) askKick(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if err != nil {
		return ui.Result{}, nil, err
	}
	viewer, err := m.viewerRole(ctx, req, g)
	if err != nil {
		return ui.Result{}, nil, err
	}
	target, err := m.repo.MemberByUUID(ctx, g.ID, action.Ref)
	if errors.Is(err, errs.ErrNotFound) {
		return denied("&cEsse jogador não está mais na guilda."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canKick(viewer, target.Role) {
		return denied("&cVocê não pode expulsar esse membro."), nil, nil
	}
	// A confirmação é um clique com a CABEÇA do alvo, não um nome digitado. A
	// origem viaja no slug para o "Voltar" devolver o admin ao painel dele.
	origin := "player"
	if req.Base == "admin_guild_members" {
		origin = "admin"
	}
	rendered, err := req.Render(ctx, kickConfirmBase+":"+g.ID+"|"+target.PlayerUUID+"|"+origin)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Open: &rendered}, nil, nil
}

// kickConfirmed expels the member whose head the viewer confirmed.
func (m *Module) kickConfirmed(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	guildID, targetUUID, origin := splitConfirmSlug(req.Slug)
	if action.Ref != "" {
		targetUUID = action.Ref
	}
	g, err := m.repo.Get(ctx, guildID)
	if errors.Is(err, errs.ErrNotFound) {
		return denied("&cEssa guilda não existe mais."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	viewer, err := m.viewerRole(ctx, req, g)
	if err != nil {
		return ui.Result{}, nil, err
	}
	target, err := m.repo.MemberByUUID(ctx, g.ID, targetUUID)
	if errors.Is(err, errs.ErrNotFound) {
		return denied("&cEsse jogador não está mais na guilda."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canKick(viewer, target.Role) {
		return denied("&cVocê não pode expulsar esse membro."), nil, nil
	}
	if err := m.repo.RemoveMember(ctx, g.ID, target.PlayerUUID); err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{GuildMemberLeft{GuildID: g.ID, PlayerUUID: target.PlayerUUID,
		PlayerName: target.PlayerName, At: m.now()}}
	rendered, err := req.Render(ctx, membersScreen(g.ID, origin))
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: fmt.Sprintf("&c%s foi expulso da guilda.", target.PlayerName),
		Sound: ui.SoundReset, Open: &rendered}, events, nil
}

// kickAborted closes the confirmation without touching the member.
func (m *Module) kickAborted(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	guildID, _, origin := splitConfirmSlug(req.Slug)
	rendered, err := req.Render(ctx, membersScreen(guildID, origin))
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: "&7Cancelado. Ninguém foi expulso.", Open: &rendered}, nil, nil
}

// askCoLeader opens the member picker: one click promotes a plain member and
// demotes a co-leader, so a single head list covers both directions.
func (m *Module) askCoLeader(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if errors.Is(err, errs.ErrNotFound) {
		return denied("&cEssa guilda não existe mais."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canManage(req.Admin, g, req.Player.UUID) {
		return denied("&cSó o dono da guilda escolhe co-líderes."), nil, nil
	}
	if !g.Active {
		return denied("&cEsta guilda está inativa."), nil, nil
	}
	rendered, err := req.Render(ctx, coLeaderPickBase+":"+g.ID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Open: &rendered}, nil, nil
}

// coLeaderToggled promotes or demotes the member whose head the owner clicked.
func (m *Module) coLeaderToggled(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if errors.Is(err, errs.ErrNotFound) {
		return denied("&cEssa guilda não existe mais."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canManage(req.Admin, g, req.Player.UUID) {
		return denied("&cSó o dono da guilda escolhe co-líderes."), nil, nil
	}
	if !g.Active {
		return denied("&cEsta guilda está inativa."), nil, nil
	}
	target, err := m.repo.MemberByUUID(ctx, g.ID, action.Ref)
	if errors.Is(err, errs.ErrNotFound) {
		return denied("&cEsse jogador não está mais na guilda."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	if target.Role == RoleOwner {
		return denied("&cO dono já é o topo da guilda."), nil, nil
	}
	next, message := RoleCoLeader, fmt.Sprintf("&a%s agora é co-líder.", target.PlayerName)
	if target.Role == RoleCoLeader {
		next, message = RoleMember, fmt.Sprintf("&e%s voltou a ser membro.", target.PlayerName)
	}
	if err := m.repo.SetRole(ctx, g.ID, target.PlayerUUID, next); err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{GuildRoleChanged{GuildID: g.ID, PlayerUUID: target.PlayerUUID,
		PlayerName: target.PlayerName, Role: next, At: m.now()}}
	rendered, err := req.Render(ctx, coLeaderPickBase+":"+g.ID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: message, Sound: ui.SoundVote, Open: &rendered}, events, nil
}

func (m *Module) askSay(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if err != nil {
		return ui.Result{}, nil, err
	}
	member, err := m.repo.IsMember(ctx, g.ID, req.Player.UUID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !member && !req.Admin {
		return denied("&cVocê não é membro desta guilda."), nil, nil
	}
	return ask(PromptSay, "Mensagem", "&eDigite no chat a mensagem para a guilda (ou 'cancelar'):", ""), nil, nil
}

func (m *Module) sayFromText(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	body := cleanText(action.Text)
	if body == "" || strings.EqualFold(body, "cancelar") {
		return ui.Result{OK: true, Message: "&7Nada foi enviado."}, nil, nil
	}
	if len([]rune(body)) > maxMessage {
		return denied(fmt.Sprintf("&cMensagem longa demais (máximo %d caracteres).", maxMessage)), nil, nil
	}
	g, err := m.repo.Get(ctx, req.Slug)
	if errors.Is(err, errs.ErrNotFound) {
		return denied("&cEssa guilda não existe mais."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	member, err := m.repo.IsMember(ctx, g.ID, req.Player.UUID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !member && !req.Admin {
		return denied("&cVocê não é membro desta guilda."), nil, nil
	}
	if err := m.repo.Say(ctx, g.ID, req.Player.UUID, req.Player.Name, body); err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{GuildMessageSent{GuildID: g.ID, PlayerUUID: req.Player.UUID,
		PlayerName: req.Player.Name, Body: body, At: m.now()}}
	rendered, err := req.Render(ctx, "guild:"+g.ID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	// O eco vai no formato do chat da guilda: o autor vê a própria linha no
	// chat (e não um "Mensagem enviada."), e os outros membros a recebem no
	// chat pelo feed. Quem escreveu não volta pelo feed — o SQL o exclui.
	return ui.Result{OK: true,
			Message: fmt.Sprintf("&8[&b%s&8] &f%s&7: &f%s", g.Tag, req.Player.Name, body),
			Sound:   ui.SoundVote,
			Open:    &rendered},
		events, nil
}

// SayCommand sends one line to the guild chat by TAG. It is the
// `/guild <tag> <mensagem>` door: the one guild action that cannot wait for a
// chest to be opened and clicked through.
type SayCommand struct {
	Tag        string
	PlayerUUID string
	PlayerName string
	Body       string
	// Admin is the plugin's assertion that the player holds the admin
	// permission, exactly like a click. It only bypasses the membership check.
	Admin bool
}

// Say is the direct chat handler. It writes the same row and publishes the same
// event as the menu flow `sayFromText`, so the notification feed (which derives
// `guild_chat` from `guild_messages`) delivers the line with no extra wiring.
func (m *Module) Say(ctx context.Context, cmd SayCommand) (cqrs.Outcome, error) {
	body := cleanText(cmd.Body)
	if body == "" {
		return cqrs.Outcome{Result: ui.Result{OK: false, Message: "&cEscreva a mensagem."}}, nil
	}
	if len([]rune(body)) > maxMessage {
		return cqrs.Outcome{Result: denied(fmt.Sprintf(
			"&cMensagem longa demais (máximo %d caracteres).", maxMessage))}, nil
	}
	if strings.TrimSpace(cmd.Tag) == "" {
		return cqrs.Outcome{Result: denied("&cInforme a tag da guilda.")}, nil
	}
	g, err := m.repo.ByTag(ctx, cmd.Tag)
	if errors.Is(err, errs.ErrNotFound) {
		return cqrs.Outcome{Result: denied("&cNenhuma guilda com esse tag.")}, nil
	}
	if err != nil {
		return cqrs.Outcome{}, err
	}
	member, err := m.repo.IsMember(ctx, g.ID, cmd.PlayerUUID)
	if err != nil {
		return cqrs.Outcome{}, err
	}
	if !member && !cmd.Admin {
		return cqrs.Outcome{Result: denied("&cVocê não é membro desta guilda.")}, nil
	}
	if err := m.repo.Say(ctx, g.ID, cmd.PlayerUUID, cmd.PlayerName, body); err != nil {
		return cqrs.Outcome{}, err
	}
	events := []cqrs.Event{GuildMessageSent{GuildID: g.ID, PlayerUUID: cmd.PlayerUUID,
		PlayerName: cmd.PlayerName, Body: body, At: m.now()}}
	// The stale screen the author may have open is not redrawn: the command
	// runs with no menu. The author sees the same echo the menu flow produces,
	// and the other members receive the line through the live feed.
	return cqrs.Outcome{
		Result: ui.Result{OK: true,
			Message: fmt.Sprintf("&8[&b%s&8] &f%s&7: &f%s", g.Tag, cmd.PlayerName, body),
			Sound:   ui.SoundVote},
		Events: events,
	}, nil
}

func (m *Module) askDeactivate(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canManage(req.Admin, g, req.Player.UUID) {
		return denied("&cSó o dono da guilda faz isso."), nil, nil
	}
	if !g.Active {
		return denied("&cEsta guilda já está inativa."), nil, nil
	}
	return ask(PromptDeactivate, "Confirmação", fmt.Sprintf(
		"&cInativar &f%s&c? Ela some das listas e do placar, mas membros e chat ficam guardados. "+
			"Digite &fINATIVAR&c para confirmar.", g.Name), "INATIVAR"), nil, nil
}

func (m *Module) deactivateFromText(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !strings.EqualFold(strings.TrimSpace(action.Text), "INATIVAR") {
		return ui.Result{OK: true, Message: "&7Cancelado. A guilda continua ativa."}, nil, nil
	}
	g, err := m.repo.Get(ctx, req.Slug)
	if errors.Is(err, errs.ErrNotFound) {
		return denied("&cEssa guilda não existe mais."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canManage(req.Admin, g, req.Player.UUID) {
		return denied("&cSó o dono da guilda faz isso."), nil, nil
	}
	if err := m.repo.SetActive(ctx, g.ID, false); err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{GuildActiveChanged{GuildID: g.ID, Active: false, At: m.now()}}

	target := "guilds"
	if req.Base == "admin_guild" {
		target = "admin_guild:" + g.ID
	}
	rendered, err := req.Render(ctx, target)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: fmt.Sprintf("&cGuilda inativada: &f%s&c.", g.Name),
		Sound: ui.SoundReset, Open: &rendered}, events, nil
}

func (m *Module) reactivate(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if errors.Is(err, errs.ErrNotFound) {
		return denied("&cEssa guilda não existe mais."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canManage(req.Admin, g, req.Player.UUID) {
		return denied("&cSó o dono da guilda faz isso."), nil, nil
	}
	if err := m.repo.SetActive(ctx, g.ID, true); err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{GuildActiveChanged{GuildID: g.ID, Active: true, At: m.now()}}
	target := "guild:" + g.ID
	if req.Base == "admin_guild" {
		target = "admin_guild:" + g.ID
	}
	rendered, err := req.Render(ctx, target)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: fmt.Sprintf("&aGuilda reativada: &f%s&a.", g.Name),
		Sound: ui.SoundCreate, Open: &rendered}, events, nil
}

func (m *Module) askRename(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canManage(req.Admin, g, req.Player.UUID) {
		return denied("&cSó o dono da guilda faz isso."), nil, nil
	}
	return ask(PromptRename, "Novo nome", "&eDigite no chat o novo nome da guilda (ou 'cancelar'):", ""), nil, nil
}

func (m *Module) renameFromText(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	name := cleanText(action.Text)
	if name == "" || strings.EqualFold(name, "cancelar") {
		return ui.Result{OK: true, Message: "&7Nada foi alterado."}, nil, nil
	}
	if len([]rune(name)) > maxNameLength {
		return denied(fmt.Sprintf("&cNome longo demais (máximo %d caracteres).", maxNameLength)), nil, nil
	}
	g, err := m.repo.Get(ctx, req.Slug)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canManage(req.Admin, g, req.Player.UUID) {
		return denied("&cSó o dono da guilda faz isso."), nil, nil
	}
	if err := m.repo.Rename(ctx, g.ID, name); err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{GuildUpdated{GuildID: g.ID, GuildName: name, Tag: g.Tag, At: m.now()}}
	rendered, err := req.Render(ctx, "guild:"+g.ID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: "&aNome alterado.", Sound: ui.SoundApply,
		Open: &rendered}, events, nil
}

func (m *Module) askRetag(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canManage(req.Admin, g, req.Player.UUID) {
		return denied("&cSó o dono da guilda faz isso."), nil, nil
	}
	return ask(PromptRetag, "Nova tag", fmt.Sprintf(
		"&eDigite no chat a nova tag (2 a %d letras MAIÚSCULAS), ou 'cancelar':", maxTagLength), ""), nil, nil
}

func (m *Module) retagFromText(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	tag := strings.TrimSpace(action.Text)
	if strings.EqualFold(tag, "cancelar") {
		return ui.Result{OK: true, Message: "&7Nada foi alterado."}, nil, nil
	}
	if !tagPattern.MatchString(tag) {
		return denied(fmt.Sprintf("&cTag inválida: use 2 a %d letras MAIÚSCULAS, sem espaços.", maxTagLength)), nil, nil
	}
	g, err := m.repo.Get(ctx, req.Slug)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canManage(req.Admin, g, req.Player.UUID) {
		return denied("&cSó o dono da guilda faz isso."), nil, nil
	}
	if err := m.repo.Retag(ctx, g.ID, tag); errors.Is(err, ErrTagTaken) {
		return denied("&cEssa tag já está em uso. Escolha outra."), nil, nil
	} else if err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{GuildUpdated{GuildID: g.ID, GuildName: g.Name, Tag: tag, At: m.now()}}
	rendered, err := req.Render(ctx, "guild:"+g.ID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: "&aTag alterada.", Sound: ui.SoundApply,
		Open: &rendered}, events, nil
}

func (m *Module) chooseTag(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	tag := ""
	if action.Ref != "clear" {
		tag = action.Ref
		// The tag must still be one the viewer may show: an old screen can carry
		// a guild the player already left.
		available, err := m.availableTags(ctx, req.Player.UUID)
		if err != nil {
			return ui.Result{}, nil, err
		}
		if !available[tag] {
			return denied("&cEssa tag não está mais disponível."), nil, nil
		}
	}
	if err := m.repo.SetTagChoice(ctx, req.Player.UUID, tag); err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{TagChosen{PlayerUUID: req.Player.UUID, Tag: tag, At: m.now()}}
	rendered, err := req.Render(ctx, "tags")
	if err != nil {
		return ui.Result{}, nil, err
	}
	message := "&aTag removida do perfil."
	if tag != "" {
		message = fmt.Sprintf("&aTag &f[%s]&a em uso.", tag)
	}
	return ui.Result{OK: true, Message: message, Sound: ui.SoundApply, Open: &rendered}, events, nil
}

// chooseTagColor paints the tag in use. The color is validated against the
// palette and stored on the GUILD as its NAME: the tag is the guild's, and the
// owner (or a co-leader) paints it for every member. An admin grant belongs to
// no guild and stays white, and the tag itself must still be one the player may
// show — a palette screen left open after leaving the guild cannot paint
// somebody else's tag.
func (m *Module) chooseTagColor(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	name := strings.ToLower(strings.TrimSpace(action.Ref))
	if !tagColorExists(name) {
		return denied("&cEssa cor não existe."), nil, nil
	}
	tag, _, err := m.repo.TagChoice(ctx, req.Player.UUID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if tag == "" {
		return denied("&cEscolha uma tag antes de pintar."), nil, nil
	}
	available, err := m.availableTags(ctx, req.Player.UUID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !available[tag] {
		return denied("&cEssa tag não está mais disponível."), nil, nil
	}
	guild, painter, err := m.tagOwner(ctx, req, tag)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if guild.ID == "" {
		return denied("&cTag de admin é sempre branca: quem pinta uma tag é a guilda dona dela."), nil, nil
	}
	if !painter {
		return denied("&cSó o dono ou um co-líder pinta a tag da guilda."), nil, nil
	}
	if err := m.repo.SetGuildTagColor(ctx, guild.ID, name); err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{GuildTagColorChosen{GuildID: guild.ID, Tag: guild.Tag,
		Color: name, PlayerUUID: req.Player.UUID, PlayerName: req.Player.Name, At: m.now()}}
	rendered, err := req.Render(ctx, "tag_colors")
	if err != nil {
		return ui.Result{}, nil, err
	}
	color := tagColor(name)
	message := fmt.Sprintf("&aTag %s&a da guilda &f%s&a agora está &f%s&a.",
		tagLabel(tag, name), guild.Name, strings.ToLower(color.Label))
	return ui.Result{OK: true, Message: message, Sound: ui.SoundApply, Open: &rendered}, events, nil
}

func (m *Module) availableTags(ctx context.Context, playerUUID string) (map[string]bool, error) {
	guilds, err := m.repo.ListForPlayer(ctx, playerUUID)
	if err != nil {
		return nil, err
	}
	adminTags, err := m.repo.AdminTags(ctx, playerUUID)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, g := range guilds {
		out[g.Tag] = true
	}
	for _, tag := range adminTags {
		out[tag] = true
	}
	return out, nil
}

/* ------------------------------------------------------------- resolution */

func (m *Module) ResolveKey(_ context.Context, key string, req menu.Request) (ui.Action, bool) {
	if id, ok := strings.CutPrefix(key, guildRowPrefix); ok {
		return ui.Action{Type: "open", Screen: "guild:" + id}, true
	}
	if id, ok := strings.CutPrefix(key, inviteRowPrefix); ok {
		return ui.Action{Type: "guild_accept", Ref: id}, true
	}
	if id, ok := strings.CutPrefix(key, memberRowPrefix); ok {
		return ui.Action{Type: "guild_kick_ask", Ref: id}, true
	}
	if id, ok := strings.CutPrefix(key, adminRowPrefix); ok {
		return ui.Action{Type: "open", Screen: "admin_guild:" + id}, true
	}
	if id, ok := strings.CutPrefix(key, tagRowPrefix); ok {
		return ui.Action{Type: "tags_choose", Ref: id}, true
	}
	if name, ok := strings.CutPrefix(key, tagColorRowPrefix); ok {
		return ui.Action{Type: "tags_color", Ref: name}, true
	}
	if rest, ok := strings.CutPrefix(key, invitePickKey); ok {
		return ui.Action{Type: actionInvitePicked, Ref: rest}, true
	}
	if uuid, ok := strings.CutPrefix(key, coLeaderPickKey); ok {
		return ui.Action{Type: actionCoLeader, Ref: uuid}, true
	}
	if rest, ok := strings.CutPrefix(key, rankRowPrefix); ok {
		if strings.HasPrefix(rest, "people.") {
			return ui.Action{Type: "open", Screen: playerRankScreen(strings.TrimPrefix(rest, "people."))}, true
		}
		if axis, id, ok := strings.Cut(rest, "."); ok && id != "" {
			return ui.Action{Type: "open", Screen: "rank_guild_" + axis + ":" + id}, true
		}
	}

	switch key {
	case "guilds.create":
		return ui.Action{Type: "guild_create_ask"}, true
	case "guilds.tags":
		return ui.Action{Type: "open", Screen: "tags"}, true
	case "guilds.invites":
		return ui.Action{Type: "open", Screen: "guild_invites"}, true
	case "guild.invite":
		return ui.Action{Type: "guild_invite_ask"}, true
	case invitePickBase + ".back":
		// O "Voltar" do seletor: a guilda dona do seletor vive no slug.
		return ui.Action{Type: "open", Screen: "guild:" + req.Slug}, true
	case coLeaderPickBase + ".back":
		return ui.Action{Type: "open", Screen: "guild:" + req.Slug}, true
	case kickConfirmBase + ".do":
		_, targetUUID, _ := splitConfirmSlug(req.Slug)
		return ui.Action{Type: actionKickDo, Ref: targetUUID}, true
	case kickConfirmBase + ".cancel", kickConfirmBase + ".back":
		return ui.Action{Type: actionKickAbort}, true
	case tagColorButton:
		return ui.Action{Type: "open", Screen: "tag_colors"}, true
	case "guild.coleader":
		return ui.Action{Type: "guild_coleader_ask"}, true
	case "guild.members":
		// A tela de membros carrega a ORIGEM no prefixo: o admin volta para o
		// painel dele, o jogador volta para a tela da guilda. Sem isso o
		// "Voltar" do admin cairia na tela do jogador.
		if req.Base == "admin_guild" {
			return ui.Action{Type: "open", Screen: "admin_guild_members:" + req.Slug}, true
		}
		return ui.Action{Type: "open", Screen: "guild_members:" + req.Slug}, true
	case "guild_members.back":
		// O "Voltar" da lista de membros. A linha do seed abre a tela da
		// guilda SEM o id, e uma tela de guilda sem slug é um baú vazio. O id
		// da guilda vive no slug da TELA ATUAL (`guild_members:<id>` ou
		// `admin_guild_members:<id>`), então a resposta é montada aqui.
		if req.Base == "admin_guild_members" {
			return ui.Action{Type: "open", Screen: "admin_guild:" + req.Slug}, true
		}
		return ui.Action{Type: "open", Screen: "guild:" + req.Slug}, true
	case "guild.chat":
		return ui.Action{Type: "guild_chat_ask"}, true
	case "guild.deactivate":
		return ui.Action{Type: "guild_deactivate_ask"}, true
	case "guild.reactivate":
		return ui.Action{Type: "guild_reactivate"}, true
	case "guild.rename":
		return ui.Action{Type: "guild_rename_ask"}, true
	case "guild.retag":
		return ui.Action{Type: "guild_retag_ask"}, true
	case "tags.clear":
		return ui.Action{Type: "tags_choose", Ref: "clear"}, true
	}

	// The pager of a guild ranking: the arrows carry no state, the page does.
	if strings.HasPrefix(req.Base, "rank_guild_") {
		switch key {
		case req.Base + ".page.prev", req.Base + ".page.next":
			page := ui.PageOf(req.Slug)
			if strings.HasSuffix(key, ".next") {
				page++
			} else {
				page--
			}
			if page < 1 {
				page = 1
			}
			screen := req.Base
			if page > 1 {
				screen = fmt.Sprintf("%s:%d", req.Base, page)
			}
			return ui.Action{Type: "open", Screen: screen}, true
		}
		if key == req.Base+".back" && req.Slug != "" {
			// Inside one guild's members the back arrow returns to the guild
			// list, not to the Placar hub.
			return ui.Action{Type: "open", Screen: req.Base}, true
		}
	}
	return ui.Action{}, false
}

// Placeholders exposes the tag the plugin may print next to the player's name.
// The menu itself does not need it; the placeholder stays here so the same
// module owns the value. The color is the guild's, resolved by the repository,
// so `{guild_tag}` and the TAB map can never disagree.
func (m *Module) Placeholders(ctx context.Context, req menu.Request) (map[string]string, error) {
	tag, color, err := m.repo.TagChoice(ctx, req.Player.UUID)
	if err != nil {
		return nil, err
	}
	value := ""
	if tag != "" {
		value = tagLabel(tag, color) + " "
	}
	return map[string]string{"{guild_tag}": value}, nil
}

/* ----------------------------------------------------------------- helpers */

func cleanText(text string) string {
	return strings.TrimSpace(ui.StripColors(text))
}

func roleLabel(role string) string {
	switch role {
	case RoleOwner:
		return "Dono da guilda"
	case RoleCoLeader:
		return "Co-líder"
	}
	return "Membro"
}

// viewerRole is the role the click ACTS with. The admin acts as the owner (the
// panel audits every guild) and the stored owner row wins over a stale
// `owner_uuid`, so a founder whose row changed still manages their guild.
func (m *Module) viewerRole(ctx context.Context, req menu.Request, g Guild) (string, error) {
	if canManage(req.Admin, g, req.Player.UUID) {
		return RoleOwner, nil
	}
	role, err := m.repo.RoleOf(ctx, g.ID, req.Player.UUID)
	if err != nil {
		return "", err
	}
	if role == RoleOwner {
		return RoleOwner, nil
	}
	return role, nil
}

// tagOwner resolves the guild that owns a tag the viewer is showing, and whether
// the viewer may paint it. A tag no guild owns is an admin grant: the zero Guild
// says so, and that tag is always white. The admin acts as the owner (the panel
// audits every guild), exactly like the rest of the guild actions.
func (m *Module) tagOwner(ctx context.Context, req menu.Request, tag string) (Guild, bool, error) {
	g, err := m.repo.ByTag(ctx, tag)
	if errors.Is(err, errs.ErrNotFound) {
		return Guild{}, false, nil
	}
	if err != nil {
		return Guild{}, false, err
	}
	role, err := m.viewerRole(ctx, req, g)
	if err != nil {
		return Guild{}, false, err
	}
	return g, canPaint(role), nil
}

// coLeaderNames is the card line the players look for: who shares the command
// with the owner. One query per render; the card already reads the chat.
func (m *Module) coLeaderNames(ctx context.Context, guildID string) ([]string, error) {
	members, err := m.repo.Members(ctx, guildID)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, 2)
	for _, member := range members {
		if member.Role == RoleCoLeader {
			names = append(names, member.PlayerName)
		}
	}
	return names, nil
}

// pageIsNumber reports whether a slug is a page (all digits) and not a guild
// id. The same screen carries both, and a guild id is a short hex string.
func pageIsNumber(slug string) bool {
	if slug == "" {
		return false
	}
	_, err := strconv.Atoi(slug)
	return err == nil
}

// splitPickTarget splits "<uuid>|<name>" from a picker row. An offline-mode
// player may have no uuid; the name is then the only identity, and it is what
// the invitation stores anyway.
func splitPickTarget(ref string) (uuid, name string, ok bool) {
	uuid, name, ok = strings.Cut(ref, "|")
	if !ok || (uuid == "" && name == "") {
		return "", "", false
	}
	return uuid, name, true
}

// splitConfirmSlug splits "<guild id>|<target uuid>|<origin>" from the kick
// confirmation. The origin decides where "Voltar" returns to.
func splitConfirmSlug(slug string) (guildID, targetUUID, origin string) {
	parts := strings.SplitN(slug, "|", 3)
	for len(parts) < 3 {
		parts = append(parts, "")
	}
	return parts[0], parts[1], parts[2]
}

// membersScreen is the member list a kick (or its cancel) returns to: the
// admin's own list when the flow started there, the player's list otherwise.
func membersScreen(guildID, origin string) string {
	if origin == "admin" {
		return "admin_guild_members:" + guildID
	}
	return "guild_members:" + guildID
}
