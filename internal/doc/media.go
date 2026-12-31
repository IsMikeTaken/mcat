package doc

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"  // the pictures that can be previewed
	_ "image/jpeg" // image.Decode reads the formats imported like this
	_ "image/png"
	"mime"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	_ "golang.org/x/image/webp" // read by image.Decode
)

// maxPixels is the largest picture decoded: 40 megapixels take about 160 MB.
const maxPixels = 40 << 20

func byteSize(n int64) string {
	switch {
	case n < 1<<10:
		return strconv.FormatInt(n, 10) + " B"
	case n < 1<<20:
		return strconv.FormatFloat(float64(n)/(1<<10), 'f', 1, 64) + " KB"
	}
	return strconv.FormatFloat(float64(n)/(1<<20), 'f', 1, 64) + " MB"
}

// magic names the common types a file without a known extension starts like.
// shortcut: net/http's sniffer knows more, but linking it adds 2 MB to the program.
func magic(head []byte) string {
	for prefix, kind := range map[string]string{
		"%PDF-": "application/pdf", "PK\x03\x04": "application/zip", "\x7fELF": "application/x-executable",
		"MZ": "application/x-msdownload", "\x1f\x8b": "application/gzip", "\x89PNG": "image/png", "\xff\xd8\xff": "image/jpeg",
	} {
		if bytes.HasPrefix(head, []byte(prefix)) {
			return kind
		}
	}
	return "application/octet-stream"
}

// describe is what is known about a file that can't be read as text.
func (d *Doc) describe() ([]string, error) {
	f, err := os.Open(d.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	head := make([]byte, 8)
	n, _ := f.Read(head)
	kind := mime.TypeByExtension(filepath.Ext(d.Path))
	if kind == "" {
		kind = magic(head[:n])
	}
	return []string{clean(filepath.Base(d.Path)), kind, byteSize(info.Size())}, nil
}

// note wraps plain lines to width as the whole document.
func (d *Doc) note(width int, lines ...string) {
	d.Lines = append(d.Lines, strings.Split(ansi.Hardwrap(strings.Join(lines, "\n"), max(width, 1), true), "\n")...)
}

func (d *Doc) loadDetails(o Opts) error {
	about, err := d.describe()
	if err != nil {
		return err
	}
	d.note(o.Width, o.Styles.Section.Wrap(about[0]), "", "Type  "+about[1], "Size  "+about[2], "",
		o.Styles.Muted.Wrap("Press e to open it with the default app."))
	d.finish()
	return nil
}

// loadImage draws a picture with half blocks: two pixels to a cell, one above the other.
func (d *Doc) loadImage(o Opts) error {
	about, err := d.describe()
	if err != nil {
		return err
	}
	f, err := os.Open(d.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	config, format, err := image.DecodeConfig(f)
	if err != nil || config.Width < 1 || config.Height < 1 {
		return d.loadDetails(o)
	}
	size := fmt.Sprintf("%d × %d", config.Width, config.Height)
	d.note(o.Width, o.Styles.Muted.Wrap(strings.Join([]string{about[0], size, about[2], strings.ToUpper(format)}, " · ")), "")
	var img image.Image
	if config.Width <= maxPixels/config.Height {
		if _, err = f.Seek(0, 0); err == nil {
			img, _, err = image.Decode(f)
		}
	}
	switch {
	case o.Source: // the facts alone
	case img == nil || err != nil:
		d.note(o.Width, o.Styles.Warning.Wrap("No preview. Press e to open it with the default app."))
	default:
		d.Lines = append(d.Lines, halfBlocks(img, o.Width)...)
	}
	d.finish()
	return nil
}

// halfBlocks scales img to at most width columns. Each pixel of the result averages a few of the source's.
func halfBlocks(img image.Image, width int) []string {
	b := img.Bounds()
	w := min(width, b.Dx())
	h := max(b.Dy()*w/b.Dx(), 1)
	at := func(x, y int) (rgb [3]uint32, ok bool) {
		var sum [4]uint32
		x0, x1 := b.Min.X+x*b.Dx()/w, b.Min.X+(x+1)*b.Dx()/w
		y0, y1 := b.Min.Y+y*b.Dy()/h, b.Min.Y+(y+1)*b.Dy()/h
		for sy := range 3 {
			for sx := range 3 {
				r, g, bl, a := img.At(x0+sx*(x1-x0)/3, y0+sy*(y1-y0)/3).RGBA()
				sum[0], sum[1], sum[2], sum[3] = sum[0]+r, sum[1]+g, sum[2]+bl, sum[3]+a
			}
		}
		if sum[3] < 9*0x8000 {
			return rgb, false
		}
		for i := range 3 {
			rgb[i] = min(uint32(uint64(sum[i])*255/uint64(sum[3])), 255) // undo the alpha premultiplying
		}
		return rgb, true
	}
	lines := make([]string, 0, (h+1)/2)
	for y := 0; y < h; y += 2 {
		var line strings.Builder
		for x := range w {
			top, upper := at(x, y)
			var low [3]uint32
			lower := false
			if y+1 < h {
				low, lower = at(x, y+1)
			}
			switch {
			case upper && lower:
				fmt.Fprintf(&line, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀", top[0], top[1], top[2], low[0], low[1], low[2])
			case upper:
				fmt.Fprintf(&line, "\x1b[0;38;2;%d;%d;%dm▀", top[0], top[1], top[2])
			case lower:
				fmt.Fprintf(&line, "\x1b[0;38;2;%d;%d;%dm▄", low[0], low[1], low[2])
			default:
				line.WriteString("\x1b[0m ")
			}
		}
		line.WriteString("\x1b[0m")
		lines = append(lines, line.String())
	}
	return lines
}
