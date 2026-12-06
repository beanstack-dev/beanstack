package utils

import (
	"beanstack/api/types"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/utils/output"
	"encoding/json"
	"fmt"
	"io"

	"github.com/jedib0t/go-pretty/v6/table"
	"gopkg.in/yaml.v3"
)

func PreformatSQL(columns []string, rows [][]string) []map[string]any {
	out := make([]map[string]any, len(rows))
	for i, r := range rows {
		out[i] = make(map[string]any)

		for j, c := range columns {
			if j >= len(r) {
				break
			}

			out[i][c] = r[j]
		}
	}

	return out
}

type SQLOutput struct {
	Columns []string   `json:"columns" yaml:"columns"`
	Rows    [][]string `json:"rows" yaml:"rows"`
}

func (s SQLOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	header := table.Row{}
	for _, c := range s.Columns {
		header = append(header, c)
	}

	tw.AppendHeader(header)

	for _, r := range s.Rows {
		row := table.Row{}
		for _, c := range r {
			row = append(row, c)
		}

		tw.AppendRow(row)
	}

	tw.Render()

	return nil
}

func (s SQLOutput) FormatJSON(writer io.Writer) error {
	preformatted := PreformatSQL(s.Columns, s.Rows)

	err := json.NewEncoder(writer).Encode(preformatted)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func (s SQLOutput) FormatYaml(writer io.Writer) error {
	preformatted := PreformatSQL(s.Columns, s.Rows)

	err := yaml.NewEncoder(writer).Encode(preformatted)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func WriteSQLResult(result *types.SqlResult) error {
	switch resp := result.GetResult().(type) {
	case *types.SqlResult_Error:
		return fmt.Errorf("error executing sql: %s", resp.Error.GetMessage())

	case *types.SqlResult_Success:
		s := SQLOutput{
			Columns: resp.Success.GetColumns(),
		}

		for _, r := range resp.Success.GetRows() {
			s.Rows = append(s.Rows, r.GetRow())
		}

		output.WriteOutput(s, commands.GlobalFlags.OutputFormat)

		return nil

	case nil:
		return fmt.Errorf("sql response contained no result")

	default:
		return fmt.Errorf("unimplemented response type: %T", resp)
	}
}
