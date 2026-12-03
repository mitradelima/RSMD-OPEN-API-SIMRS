// Package console perintah CLI. Client didaftarkan manual di clients.json (lihat docs/auth.md).
//
//	api client:check
package console

import (
	"api-simrs/internal/config"
	"api-simrs/internal/modules/client"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
)

// IsCommand true bila argumen pertama adalah perintah CLI (bukan menjalankan server).
func IsCommand(args []string) bool {
	return len(args) > 0 && strings.HasPrefix(args[0], "client:")
}

// Run menjalankan perintah CLI.
func Run(cfg *config.Config, args []string, out io.Writer) error {
	if args[0] != "client:check" {
		return fmt.Errorf("perintah tidak dikenal: %s (ada: client:check)", args[0])
	}

	clients, err := client.New(cfg.ClientsFile).Repo.Load()
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "CLIENT_ID\tNAMA\tAKTIF\tKEY\tSCOPES")
	broken := 0
	for _, c := range clients {
		key := c.Key.Alg + " " + c.Key.Fingerprint
		if c.KeyErr != nil {
			key, broken = "RUSAK: "+c.KeyErr.Error(), broken+1
		}
		active := "ya"
		if !c.Active {
			active = "tidak"
		}
		scopes := strings.Join(c.Scopes, ",")
		if scopes == "" {
			scopes = "-"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", c.ClientID, c.Name, active, key, scopes)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if broken > 0 {
		return fmt.Errorf("%d client punya public key yang tidak bisa dipakai", broken)
	}
	fmt.Fprintf(out, "\n%s OK, %d client.\n", cfg.ClientsFile, len(clients))
	return nil
}

// Exit cetak error lalu keluar dengan kode 1.
func Exit(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
