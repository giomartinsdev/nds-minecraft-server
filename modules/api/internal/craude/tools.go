package craude

import (
	"sort"
	"strings"
)

// ToolDefinitions returns the read-only tools exposed to the model.
func ToolDefinitions(withSettings bool) []Tool {
	tools := []Tool{
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "buscar_no_servidor",
				Description: "Procura um ou mais termos nos arquivos de configuração, nas listagens de diretório e nos datapacks atuais do servidor. Retorna os caminhos mais relevantes e as linhas com contexto. Os arquivos estão majoritariamente em inglês; se o termo em português não retornar nada, tente o equivalente em inglês. Para perguntas sobre plugins/datapacks existentes, busque por plugins ou datapacks para achar os arquivos de índice.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"termo": map[string]any{
							"type":        "string",
							"description": "Termo a procurar, sem diferenciar maiúsculas/minúsculas ou acentos.",
						},
					},
					"required": []string{"termo"},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "ler_arquivo_do_servidor",
				Description: "Lê o conteúdo redigido de um arquivo retornado por buscar_no_servidor. Use o caminho exato.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"caminho": map[string]any{
							"type":        "string",
							"description": "Caminho exato do arquivo, como retornado pela busca.",
						},
					},
					"required": []string{"caminho"},
				},
			},
		},
	}
	if withSettings {
		tools = append(tools, Tool{
			Type: "function",
			Function: ToolFunction{
				Name:        "consultar_configuracao_do_jogo",
				Description: "Consulta regras e números de gameplay em server_settings pelo termo da chave ou do valor (ex.: iron-golem, coracao, heart, taxa de imposto).",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"termo": map[string]any{
							"type":        "string",
							"description": "Termo da chave ou valor da configuração.",
						},
					},
					"required": []string{"termo"},
				},
			},
		})
	}
	return tools
}

var searchAliases = map[string]string{
	"fotossintese": "photosynthesis",
	"coracao":      "heart",
	"coracoes":     "heart",
	"mending":      "mending",
}

var stopWords = map[string]bool{
	// Portuguese
	"a": true, "o": true, "as": true, "os": true, "um": true, "uma": true,
	"de": true, "da": true, "do": true, "das": true, "dos": true,
	"em": true, "no": true, "na": true, "nos": true, "nas": true,
	"que": true, "como": true, "para": true, "por": true, "com": true,
	"ou": true, "se": true, "ao": true, "e": true, "eh": true,
	"qual": true, "quais": true, "onde": true, "tem": true, "ter": true,
	"consigo": true, "conseguir": true, "pegar": true, "pega": true,
	"pra": true, "eu": true, "cada": true, "sabe": true, "voce": true,
	// English
	"the": true, "of": true, "in": true, "to": true, "and": true, "or": true,
	"for": true, "with": true, "is": true, "are": true, "how": true,
	"can": true, "an": true, "on": true, "at": true,
}

func queryWords(term string) []string {
	normalized := strings.TrimSpace(normalizeSearch(term))
	if normalized == "" {
		return nil
	}
	raw := strings.Fields(normalized)
	words := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, word := range raw {
		if seen[word] {
			continue
		}
		seen[word] = true
		if len(word) < 2 || stopWords[word] {
			continue
		}
		words = append(words, word)
	}
	if len(words) == 0 {
		return raw
	}
	return words
}

func searchSnapshot(snap Snapshot, term string) (string, []string) {
	display := strings.TrimSpace(term)
	if display == "" {
		return "Termo de busca vazio.", nil
	}
	words := queryWords(term)
	if len(words) == 0 {
		return "Termo de busca vazio.", nil
	}
	expanded := make([]string, 0, len(words)+2)
	seen := map[string]bool{}
	for _, word := range words {
		if !seen[word] {
			seen[word] = true
			expanded = append(expanded, word)
		}
		if alias, ok := searchAliases[word]; ok {
			for _, extra := range strings.Fields(alias) {
				if !seen[extra] {
					seen[extra] = true
					expanded = append(expanded, extra)
				}
			}
		}
	}
	text, cited := searchSnapshotRanked(snap, display, expanded)
	if len(cited) == 0 {
		normalized := strings.Join(words, " ")
		if alias, ok := searchAliases[normalized]; ok {
			return searchSnapshotRanked(snap, alias, strings.Fields(alias))
		}
	}
	return text, cited
}

type sourceHit struct {
	src       Source
	lines     []int
	score     int
	pathMatch bool
}

func searchSnapshotRanked(snap Snapshot, displayTerm string, words []string) (string, []string) {
	hits := make([]sourceHit, 0, 16)
	for _, src := range snap.Sources {
		normPath := normalizeSearch(src.Path)
		pathWords := 0
		for _, word := range words {
			if strings.Contains(normPath, word) {
				pathWords++
			}
		}
		lines := strings.Split(src.Content, "\n")
		lineHits := make([]int, 0, 4)
		fileWords := map[string]bool{}
		for _, word := range words {
			if pathWords > 0 && strings.Contains(normPath, word) {
				fileWords[word] = true
			}
		}
		bestLine := 0
		for i, line := range lines {
			normLine := normalizeSearch(line)
			matched := 0
			for _, word := range words {
				if strings.Contains(normLine, word) {
					matched++
					fileWords[word] = true
				}
			}
			if matched == 0 {
				continue
			}
			if matched > bestLine {
				bestLine = matched
				lineHits = []int{i}
			} else if matched == bestLine && len(lineHits) < 4 {
				lineHits = append(lineHits, i)
			}
		}
		if len(fileWords) == 0 {
			continue
		}
		hits = append(hits, sourceHit{
			src:       src,
			lines:     lineHits,
			score:     len(fileWords)*10 + bestLine*5 + pathWords*2,
			pathMatch: pathWords > 0,
		})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].src.Path < hits[j].src.Path
	})

	var out strings.Builder
	out.WriteString("Ocorrências para \"" + displayTerm + "\":\n")
	cited := make([]string, 0, 8)
	files := 0
	for _, hit := range hits {
		files++
		cited = append(cited, hit.src.Path)
		out.WriteString("\nArquivo: " + hit.src.Path + "\n")
		if len(hit.lines) == 0 {
			out.WriteString("  (correspondência no caminho do arquivo)\n")
		}
		lines := strings.Split(hit.src.Content, "\n")
		shown := map[int]bool{}
		for _, hitLine := range hit.lines {
			for i := hitLine - 1; i <= hitLine+1; i++ {
				if i < 0 || i >= len(lines) || shown[i] {
					continue
				}
				shown[i] = true
				line := truncateRunes(strings.TrimSpace(lines[i]), 500)
				out.WriteString("  " + line + "\n")
			}
		}
		if files >= 20 || out.Len() >= 12000 {
			break
		}
	}
	if files == 0 {
		msg := "Nenhuma ocorrência de \"" + displayTerm + "\" nas fontes atuais do servidor. Os arquivos estão majoritariamente em inglês; tente o termo equivalente em inglês."
		return msg, nil
	}
	text := out.String()
	if len(text) > 12000 {
		text = truncateRunes(text, 12000) + "\n[truncado]\n"
	}
	return text, cited
}

func formatFile(src Source) string {
	content := src.Content
	truncated := false
	if len([]rune(content)) > 7000 {
		content = string([]rune(content)[:7000])
		truncated = true
	}
	var b strings.Builder
	b.WriteString("Arquivo: " + src.Path + "\n")
	b.WriteString("Tipo: " + src.Kind + "\n")
	b.WriteString("Conteúdo:\n")
	b.WriteString(content)
	if truncated {
		b.WriteString("\n[truncado]")
	}
	b.WriteString("\n")
	return b.String()
}

func truncateRunes(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max]) + "…"
}
