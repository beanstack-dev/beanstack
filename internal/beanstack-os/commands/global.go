package commands

import (
	"fmt"

	"github.com/jedib0t/go-pretty/v6/list"
	"github.com/jedib0t/go-pretty/v6/table"
)

var GlobalFlags globalFlags

type globalFlags struct {
	OutputFormat string
	PlainStyle   string
	Transport    string
	NodeAddress  string
	NodePort     int
}

func (g globalFlags) GetNodeAddress() string {
	return fmt.Sprintf("%s:%d", g.NodeAddress, g.NodePort)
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
