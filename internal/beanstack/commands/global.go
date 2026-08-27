package commands

import (
	"fmt"

	"github.com/jedib0t/go-pretty/v6/list"
	"github.com/jedib0t/go-pretty/v6/table"
)

var GlobalFlags globalFlags

func ValidatePlainStyle(style string) error {
	switch style {
	case "ascii", "block", "rounded":
		return nil
	default:
		return fmt.Errorf("unknown plain style %q, expected ascii, block or rounded", style)
	}
}

type globalFlags struct {
	Profile      string
	OutputFormat string
	PlainStyle   string
}

func (g globalFlags) GetTableStyle() table.Style {
	switch g.PlainStyle {
	case "ascii":
		return table.StyleDefault
	case "block":
		return table.StyleRounded
	case "rounded":
		return table.StyleRounded
	default:
		return table.StyleDefault
	}
}

func (g globalFlags) GetListStyle() list.Style {
	switch g.PlainStyle {
	case "ascii":
		return list.StyleDefault
	case "block":
		return list.StyleConnectedLight
	case "rounded":
		return list.StyleConnectedRounded
	default:
		return list.StyleDefault
	}
}
