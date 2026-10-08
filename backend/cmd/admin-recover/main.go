// admin-recover issues a fresh one-time activation link for an account, for the
// operator who can run commands on the server. It is how an install is recovered when
// no administrator can sign in any more (every Passkey lost, or the Passkey settings
// were wrong).
//
//	docker exec dgt-backend /app/admin-recover --user shengda.yu
//	docker exec dgt-backend /app/admin-recover --user shengda.yu --revoke-passkeys
//
// It sets no password and skips no check: the person still has to open the link and
// register a Passkey. Being able to run it is the security boundary, because anyone who
// can run commands inside the container can already read the database. Every use is
// recorded in the audit trail.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dgt-saas/backend/internal/modules/auth"
)

func main() {
	user := flag.String("user", "", "username of the account to recover (required)")
	revoke := flag.Bool("revoke-passkeys", false, "also remove the account's registered Passkeys (device lost or suspected compromised)")
	flag.Parse()

	if strings.TrimSpace(*user) == "" {
		fmt.Fprintln(os.Stderr, "usage: admin-recover --user <username> [--revoke-passkeys]")
		os.Exit(2)
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is not set")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot connect to the database: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()

	p := auth.NewProvisioner(pool, auth.NewInvitationService(pool))
	userID, token, removed, err := p.Recover(ctx, *user, *revoke)
	if err != nil {
		if errors.Is(err, auth.ErrNoSuchUser) {
			fmt.Fprintf(os.Stderr, "no active account with the username %q\n", *user)
		} else {
			fmt.Fprintf(os.Stderr, "recovery failed: %v\n", err)
		}
		os.Exit(1)
	}

	link := "/activate/" + token
	if origin := strings.TrimSpace(strings.SplitN(os.Getenv("WEBAUTHN_RP_ORIGINS"), ",", 2)[0]); origin != "" {
		link = strings.TrimRight(origin, "/") + link
	}

	fmt.Printf("Account:     %s (%s)\n", *user, userID)
	if *revoke {
		fmt.Printf("Passkeys removed: %d\n", removed)
	}
	fmt.Printf("Activation link (valid %d hours, single use, shown once):\n\n  %s\n\n", int(auth.InvitationTTL.Hours()), link)
	fmt.Println("Any earlier unused link for this account no longer works. This was recorded in the audit trail.")
}
