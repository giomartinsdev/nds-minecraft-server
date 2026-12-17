package craude

import (
	"strings"
)

// ToolDefinitions returns the read-only tools exposed to the model.
func ToolDefinitions(withSettings bool) []Tool {
	tools := []Tool{
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "buscar_no_servidor",
				Description: "Procura um termo (palavra ou trecho) nos arquivos de configuração e datapacks atuais do servidor. Retorna os caminhos e as linhas com contexto. Os arquivos estão majoritariamente em inglês; se o termo em português não retornar nada, tente o equivalente em inglês.",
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
				Description: "Consulta regras e números de gameplay em server_settings pelo termo da chave ou do valor (ex.: montaria, doma, iron-golem).",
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
}

func containsWords(haystack string, words []string) bool {
	for _, word := range words {
		if !strings.Contains(haystack, word) {
			return false
		}
	}
	return true
}

func searchSnapshot(snap Snapshot, term string) (string, []string) {
	normalized := strings.TrimSpace(normalizeSearch(term))
	if normalized == "" {
		return "Termo de busca vazio.", nil
	}
	words := strings.Fields(normalized)
	if len(words) == 0 {
		return "Termo de busca vazio.", nil
	}
	text, cited := searchSnapshotExact(snap, strings.TrimSpace(term), words)
	if len(cited) == 0 {
		if alias, ok := searchAliases[normalized]; ok {
			return searchSnapshotExact(snap, alias, strings.Fields(alias))
		}
	}
	return text, cited
}

func searchSnapshotExact(snap Snapshot, displayTerm string, words []string) (string, []string) {
	var out strings.Builder
	out.WriteString("Ocorrências para \"" + displayTerm + "\":\n")
	cited := make([]string, 0, 8)
	files := 0
	for _, src := range snap.Sources {
		pathMatch := containsWords(normalizeSearch(src.Path), words)
		lines := strings.Split(src.Content, "\n")
		hits := make([]int, 0, 3)
		for i, line := range lines {
			if containsWords(normalizeSearch(line), words) {
				hits = append(hits, i)
				if len(hits) >= 3 {
					break
				}
			}
		}
		if len(hits) == 0 && !pathMatch {
			continue
		}
		files++
		cited = append(cited, src.Path)
		out.WriteString("\nArquivo: " + src.Path + "\n")
		if len(hits) == 0 {
			out.WriteString("  (correspondência no caminho do arquivo)\n")
		}
		shown := map[int]bool{}
		for _, hit := range hits {
			for i := hit - 1; i <= hit+1; i++ {
				if i < 0 || i >= len(lines) || shown[i] {
					continue
				}
				shown[i] = true
				line := truncateRunes(strings.TrimSpace(lines[i]), 500)
				out.WriteString("  " + line + "\n")
			}
		}
		if files >= 12 || out.Len() >= 8000 {
			break
		}
	}
	if files == 0 {
		msg := "Nenhuma ocorrência de \"" + displayTerm + "\" nas fontes atuais do servidor. Os arquivos estão majoritariamente em inglês; tente o termo equivalente em inglês."
		return msg, nil
	}
	text := out.String()
	if len(text) > 8000 {
		text = truncateRunes(text, 8000) + "\n[truncado]\n"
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
