package theme

import (
	"image/color"
	"testing"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func TestPageAdaptsWithoutChangingTheChosenVariant(t *testing.T) {
	for _, test := range []struct{ name, matching, opposite string }{
		{"sakura", "#102030", "#ffffff"}, {"sakura-light", "#fffaf0", "#000000"},
	} {
		th := Builtin[test.name]
		paper := th.Page(nil, false)
		rgb := color.RGBAModel.Convert
		if rgb(th.Page(col(test.matching), false).Background) == rgb(paper.Background) ||
			rgb(th.Page(col(test.opposite), false).Background) != rgb(paper.Background) {
			t.Errorf("%s did not preserve its variant and adapt to a matching terminal", test.name)
		}
		highlight := lipgloss.NewStyle().Background(col(th.Tokens.SelBg)).Render("界")
		frame := paper.Paint("A"+highlight+"B", 6)
		cells := uv.NewStyledString(frame).Lines(ansi.GraphemeWidth)[0]
		if ansi.StringWidth(frame) != 6 || rgb(cells[1].Style.Bg) != rgb(col(th.Tokens.SelBg)) ||
			rgb(cells[2].Style.Bg) != rgb(paper.Background) || rgb(cells[len(cells)-1].Style.Bg) != rgb(paper.Background) {
			t.Errorf("%s lost the page or selection after styling a wide glyph", test.name)
		}
	}
	if p := Builtin["monochrome"].Page(col("#fafafa"), false); p.Background != nil {
		t.Error("monochrome should use the terminal background")
	}
}
