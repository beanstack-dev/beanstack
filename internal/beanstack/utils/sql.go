package utils

func PreformatSql(columns []string, rows [][]string) []map[string]any {
	out := make([]map[string]any, len(rows))
	for i, r := range rows {
		out[i] = make(map[string]any)
		for j, c := range columns {
			out[i][c] = r[j]
		}
	}
	return out
}
