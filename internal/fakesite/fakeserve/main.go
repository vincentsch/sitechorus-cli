// Command fakeserve runs the fake SiteChorus site on 127.0.0.1 for the
// conformance check. It accepts fakesite.FixtureToken, writes its address to
// the file given with -url-file, and serves until it is stopped. It is test
// infrastructure, not part of the sitechorus command set.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

func main() {
	urlFile := flag.String("url-file", "", "file to write the fake site's address to")
	printToken := flag.Bool("print-token", false, "print the fixture token and exit")
	approve := flag.Bool("approve-logins", false, "approve every device login after one pending poll, for trying sitechorus login by hand")
	flag.Parse()
	if *printToken {
		fmt.Println(fakesite.FixtureToken)
		return
	}
	srv := fakesite.NewServer(fakesite.Options{})
	defer srv.Close()
	if *approve {
		srv.Site.ApproveAfterPolls(1)
		srv.Mount(fakesite.MountPlain).ApproveAfterPolls(1)
	}
	if *urlFile != "" {
		if err := os.WriteFile(*urlFile, []byte(srv.URL+"\n"), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	} else {
		fmt.Println(srv.URL)
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
}
