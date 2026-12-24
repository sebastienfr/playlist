// Command playlist-admin creates host accounts and resets their passwords. It
// is not shipped in the server image.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"golang.org/x/term"

	"github.com/sebastienfr/playlist/internal/auth"
	"github.com/sebastienfr/playlist/internal/config"
	"github.com/sebastienfr/playlist/internal/firestoreclient"
)

const (
	cmdCreateHost  = "create-host"
	cmdSetPassword = "set-password"
	flagLogin      = "login"
	flagProd       = "prod"
	minPassword    = 10
	usage          = "usage: playlist-admin create-host|set-password --login L [--prod]"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "playlist-admin:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 || (args[0] != cmdCreateHost && args[0] != cmdSetPassword) {
		return errors.New(usage)
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	raw := fs.String(flagLogin, "", "login (lowercased)")
	prod := fs.Bool(flagProd, false, "target the production Firestore")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	login, ok := auth.NormalizeLogin(*raw)
	if !ok {
		return fmt.Errorf("--%s must match [a-z0-9][a-z0-9._-]{0,63}", flagLogin)
	}
	if emulator := os.Getenv(config.KeyEmulatorHost) != ""; emulator == *prod {
		return fmt.Errorf("set %s for a local account, or pass --%s without it", config.KeyEmulatorHost, flagProd)
	}
	hash, err := promptHash()
	if err != nil {
		return err
	}
	client, err := firestoreclient.New(ctx, config.DefaultProject, config.Database)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	store := auth.NewStore(client)
	if args[0] == cmdCreateHost {
		if err := store.CreateUser(ctx, login, hash); err != nil {
			return fmt.Errorf("create %s: %w", login, err)
		}
		fmt.Printf("host %s created\n", login)
		return nil
	}
	revoked, err := store.SetPassword(ctx, login, hash)
	if err != nil {
		return fmt.Errorf("set password for %s: %w", login, err)
	}
	fmt.Printf("password updated for %s, %d session(s) closed\n", login, revoked)
	return nil
}

func promptHash() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("the password must be typed in a terminal")
	}
	read := func(prompt string) (string, error) {
		fmt.Print(prompt)
		b, err := term.ReadPassword(fd)
		fmt.Println()
		return string(b), err
	}
	first, err := read("Password: ")
	if err != nil {
		return "", err
	}
	if len([]rune(first)) < minPassword {
		return "", fmt.Errorf("use at least %d characters", minPassword)
	}
	second, err := read("Again: ")
	if err != nil {
		return "", err
	}
	if first != second {
		return "", errors.New("the passwords differ")
	}
	hasher, err := auth.NewHasher(auth.DefaultParams)
	if err != nil {
		return "", err
	}
	return hasher.Hash(first)
}
