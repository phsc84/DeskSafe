// Command server runs DeskSafe's server for the tests in web/e2e: with all
// tools, and with dialogs that are answered on standard input. Each line is
// the answer to the next dialog: paths separated by "|", or nothing for
// Cancel. It prints the URL to open.
package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/phsc84/desksafe/internal/server"
	"github.com/phsc84/desksafe/web"
)

type dialogs struct{ answers chan []string }

func (d dialogs) many() ([]string, error) { return <-d.answers, nil }

func (d dialogs) one() (string, error) {
	if p := <-d.answers; len(p) > 0 {
		return p[0], nil
	}
	return "", nil
}

func (d dialogs) Open(string, bool) ([]string, error)                { return d.many() }
func (d dialogs) OpenAny(string) ([]string, error)                   { return d.many() }
func (d dialogs) OpenImages(string) ([]string, error)                { return d.many() }
func (d dialogs) OpenAudio(string) ([]string, error)                 { return d.many() }
func (d dialogs) OpenFolders(string) ([]string, error)               { return d.many() }
func (d dialogs) OpenFolder(string) (string, error)                  { return d.one() }
func (d dialogs) OpenCover(string) (string, error)                   { return d.one() }
func (d dialogs) OpenExport(string) (string, error)                  { return d.one() }
func (d dialogs) Save(string, string) (string, error)                { return d.one() }
func (d dialogs) SaveReport(string, string) (string, error)          { return d.one() }
func (d dialogs) SavePicture(string, string, string) (string, error) { return d.one() }
func (d dialogs) OpenFile(p string) error                            { fmt.Println("opened", p); return nil }
func (d dialogs) Reveal(p string) error                              { fmt.Println("revealed", p); return nil }

func main() {
	d := dialogs{make(chan []string, 100)}
	go func() {
		for in := bufio.NewScanner(os.Stdin); in.Scan(); {
			var paths []string
			if in.Text() != "" {
				paths = strings.Split(in.Text(), "|")
			}
			d.answers <- paths
		}
		os.Exit(0) // the test has ended
	}()
	s, err := server.New(server.Options{Dialogs: d, Assets: web.Assets, Version: "test", Experimental: true})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(s.URL())
	if err := s.Serve(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
