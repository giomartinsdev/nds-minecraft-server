package tests

import (
	"context"
	"fmt"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// O Pix é uma transferência de carteira: o dinheiro existe no Postgres, então
// ao contrário dos corações a API não move posse no mundo — ela move as duas
// linhas na mesma transação. O único comando que ela devolve é o aviso privado
// ao destinatário, porque chat é coisa do plugin. O elenco de destinos continua
// vindo do retrato de corações que a home já carrega, porque é o plugin que
// conhece quem está online.
//
// Estes passos provam três coisas que um duplo de banco esconderia: o débito e
// o crédito são atômicos, o valor é validado antes de qualquer escrita, e o id
// do prompt é a chave de idempotência de uma resposta repetida.

func registerPixSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	// O banco do dev nasceu com o Pix na home e a porta da NDSCoin na coluna da
	// esquerda. Este passo devolve o banco a esse estado para o cenário de
	// migração provar que o seed move as duas linhas.
	sc.Step(`^um banco com o Pix na home e a porta da NDSCoin na coluna da esquerda$`, func() error {
		if _, err := pool.Exec(ctx(), `
			INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action)
			VALUES ('nds', 22, 'main.pix', 'GOLD_NUGGET', '&a&lPix', '[]'::jsonb, 1,
			        '{"type":"open","screen":"pix"}'::jsonb)
			ON CONFLICT (screen_id, slot) DO UPDATE
			SET key = EXCLUDED.key, material = EXCLUDED.material, name = EXCLUDED.name,
			    lore = EXCLUDED.lore, action = EXCLUDED.action`); err != nil {
			return fmt.Errorf("plant the home Pix: %w", err)
		}
		if _, err := pool.Exec(ctx(), `
			UPDATE screen_items SET slot = 20
			WHERE screen_id = 'ndscoin' AND key = 'ndscoin.pix'`); err != nil {
			return fmt.Errorf("move the NDSCoin Pix back: %w", err)
		}
		return nil
	})

	// Abrir o Pix é um clique na porta dentro da NDSCoin, não um GET: é o
	// clique que carrega o elenco online (o mesmo retrato que o plugin manda no
	// `nds`).
	sc.Step(`^o jogador "([^"]*)" abre o pix$`, func(player string) error {
		w.hearts = portraitOfAlex().payload()
		return w.clickHearts("ndscoin", player, "ndscoin.pix", nil)
	})

	// O caminho REAL de produção: o clique que abre a NDSCoin leva o retrato (a
	// `nds` é tela de corações), mas o clique na porta do Pix sai da NDSCoin —
	// que não desenha corações e, por isso, viaja sem retrato. A API tem que
	// lembrar o último elenco que AQUELE jogador mandou.
	sc.Step(`^o jogador "([^"]*)" abre o pix pelo menu sem retrato na porta$`,
		func(player string) error {
			w.hearts = portraitOfAlex().payload()
			if err := w.clickHearts("nds", player, "main.ndscoin", nil); err != nil {
				return err
			}
			w.hearts = ui.Hearts{}
			return w.clickHearts("ndscoin", player, "ndscoin.pix", nil)
		})

	sc.Step(`^o jogador "([^"]*)" abre o pix sem ninguém online$`, func(player string) error {
		alone := portraitOfAlex()
		alone.roster = []ui.HeartOwner{{UUID: uuidOf(player), Name: player}}
		w.hearts = alone.payload()
		return w.clickHearts("ndscoin", player, "ndscoin.pix", nil)
	})

	sc.Step(`^o jogador "([^"]*)" abre o pix com (\d+) jogadores online$`,
		func(player string, n int) error {
			return w.openHearts("pix", player, portraitWithPlayers(n))
		})

	// Escolher uma linha da lista abre o prompt do valor. O clique leva o
	// retrato, como o plugin manda em toda tela do Pix.
	sc.Step(`^o jogador "([^"]*)" escolhe "([^"]*)" no pix$`, func(player, name string) error {
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
		}
		return w.clickHearts(w.render.Screen, player, it.Key, nil)
	})

	// A chave crua existe para o caso que o render não desenha: o próprio
	// jogador (a lista o exclui) ou uma tela que ficou aberta.
	sc.Step(`^o jogador "([^"]*)" clica na chave "([^"]*)" no pix$`, func(player, key string) error {
		return w.clickHearts(w.render.Screen, player, key, nil)
	})

	// Navegação da lista: o item "Próxima página" carrega a chave derivada do
	// pager, e o clique precisa do retrato para a próxima página ter elenco.
	sc.Step(`^o jogador "([^"]*)" clica no item "([^"]*)" no pix$`, func(player, name string) error {
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
		}
		return w.clickHearts(w.render.Screen, player, it.Key, nil)
	})

	sc.Step(`^o pix pede o valor para "([^"]*)"$`, func(name string) error {
		if w.result.Prompt == nil {
			return fmt.Errorf("result without prompt: %s", w.body)
		}
		text := strings.ToLower(ui.StripColors(w.result.Prompt.Text))
		if !strings.Contains(text, strings.ToLower(name)) {
			return fmt.Errorf("prompt %q does not mention %q", w.result.Prompt.Text, name)
		}
		return nil
	})

	// A resposta repetida usa o MESMO prompt id: é o que uma retentativa de
	// rede faz. A primeira resposta precisa ter dado certo; a segunda prova que
	// o id sozinho impede o segundo débito.
	sc.Step(`^o jogador "([^"]*)" responde o texto "([^"]*)" duas vezes$`,
		func(player, text string) error {
			if w.result.Prompt == nil {
				return fmt.Errorf("no prompt was asked before the answer")
			}
			id, screen := w.result.Prompt.ID, w.render.Screen
			if err := w.answer(screen, player, id, text); err != nil {
				return err
			}
			if !w.result.OK {
				return fmt.Errorf("first answer failed: %s", w.body)
			}
			return w.answer(screen, player, id, text)
		})

	// O retrato da tela é do instante em que ela abriu. O destino já está no
	// prompt pelo UUID; perder o jogador do elenco não pode perder o dinheiro.
	sc.Step(`^o jogador "([^"]*)" sai do servidor$`, func(string) error {
		return nil
	})

	sc.Step(`^a carteira de "([^"]*)" no banco tem (\d+) coins$`,
		func(player string, want int) error {
			var got int64
			err := pool.QueryRow(ctx(),
				`SELECT balance FROM wallets WHERE player_uuid = $1`, uuidOf(player)).Scan(&got)
			if err != nil {
				return fmt.Errorf("wallet of %q: %w", player, err)
			}
			if got != int64(want) {
				return fmt.Errorf("wallet of %q is %d, expected %d", player, got, want)
			}
			return nil
		})

	sc.Step(`^o banco registrou (\d+) pix$`, func(want int) error {
		var got int
		if err := pool.QueryRow(ctx(), `SELECT count(*) FROM pix_transfers`).Scan(&got); err != nil {
			return fmt.Errorf("count pix transfers: %w", err)
		}
		if got != want {
			return fmt.Errorf("%d pix transfers recorded, expected %d", got, want)
		}
		return nil
	})

	// O aviso ao destinatário viaja como UM comando de console (`!`), porque a
	// API não fala com o mundo: ela só sabe qual linha o plugin deve rodar.
	// `execute as` num seletor por NOME alcança aquele jogador e mais ninguém, e
	// roda ZERO vezes (sem erro) quando ele saiu — um `tellraw` direto imprimiria
	// "No player was found" no console. Broadcast contaria o valor do Pix para o
	// servidor inteiro.
	sc.Step(`^o chat recebe um aviso privado para "([^"]*)"$`, func(name string) error {
		command := w.result.Command
		prefix := "!execute as @a[name=" + name + "] run tellraw @s "
		if !strings.HasPrefix(command, prefix) {
			return fmt.Errorf("aviso %q, esperado um %q privado", command, prefix)
		}
		if strings.Contains(command, "@a ") {
			return fmt.Errorf("aviso %q parece um broadcast, não uma mensagem privada", command)
		}
		return nil
	})

	sc.Step(`^o aviso menciona "([^"]*)"$`, func(text string) error {
		if !strings.Contains(w.result.Command, text) {
			return fmt.Errorf("aviso %q não menciona %q", w.result.Command, text)
		}
		return nil
	})

	// A resposta repetida já foi paga: avisar de novo faria o destinatário ver
	// o mesmo Pix duas vezes.
	sc.Step(`^o chat não recebe aviso para "([^"]*)"$`, func(string) error {
		if w.result.Command != "" {
			return fmt.Errorf("resposta repetida avisou de novo: %q", w.result.Command)
		}
		return nil
	})
}
