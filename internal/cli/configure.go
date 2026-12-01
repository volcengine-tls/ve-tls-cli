package cli

import (
	"errors"
	"strings"

	"github.com/volcengine-tls/ve-tls-cli/internal/config"
)

func runConfigure(ctx *Context, args []string, ssoFactory ssoAdapterFactory) (any, error) {
	helpLookup := func(command string) (string, bool) {
		switch command {
		case "sso-session":
			return usageConfigureSSOSession(), true
		case "sso":
			return usageConfigureSSO(), true
		default:
			return "", false
		}
	}
	return runSubcommandGroup(args, usageConfigure(), nil, helpLookup, func(command string, commandArgs []string) (any, error) {
		if err := ctx.LoadConfig(); err != nil {
			return nil, err
		}
		var (
			out any
			err error
		)
		switch command {
		case "set":
			out, err = configureSet(ctx, commandArgs)
		case "migrate-credentials":
			out, err = configureMigrateCredentials(ctx, commandArgs)
		case "use":
			out, err = configureUse(ctx, commandArgs)
		case "show":
			out, err = configureShow(ctx, commandArgs)
		case "list":
			out, err = configureList(ctx, commandArgs)
		case "delete":
			out, err = configureDelete(ctx, commandArgs)
		case "profile":
			out, err = runConfigureProfile(ctx, commandArgs)
		case "cred":
			out, err = runConfigureCred(ctx, commandArgs)
		case "project":
			out, err = runConfigureProject(ctx, commandArgs)
		case "sso-session":
			out, err = runConfigureSSOSession(ctx, commandArgs)
		case "sso":
			factory := ssoFactory
			if factory == nil {
				factory = newProductionSSOAdapter
			}
			out, err = runConfigureSSOWithFactory(ctx, commandArgs, factory)
		default:
			return nil, errors.New("unknown configure command: " + command)
		}
		return out, withScopedHelpHint(err, "volclog configure "+command)
	})
}

func configureMigrateCredentials(ctx *Context, args []string) (any, error) {
	if len(args) != 0 {
		return nil, errors.New("configure migrate-credentials accepts no arguments")
	}
	var profiles, shared int
	err := ctx.UpdateConfig(func(cfg *config.Config) error {
		var migrateErr error
		profiles, shared, migrateErr = cfg.MigrateCredentials(ctx.cfgPath)
		return migrateErr
	})
	if err != nil {
		return nil, err
	}
	return map[string]int{"migrated_profiles": profiles, "migrated_shared_credentials": shared}, nil
}

func runConfigureProfile(ctx *Context, args []string) (any, error) {
	if len(args) == 0 {
		return nil, &usageError{Text: usageConfigure(), ExitCode: 1}
	}
	if args[0] == "-h" || args[0] == "--help" {
		return nil, &usageError{Text: usageConfigure(), ExitCode: 0}
	}
	switch args[0] {
	case "add":
		if len(args) < 2 {
			return nil, errors.New("missing profile name")
		}
		mapped := make([]string, 0, len(args)+1)
		mapped = append(mapped, "--profile", args[1])
		mapped = append(mapped, args[2:]...)
		return configureSet(ctx, mapped)
	case "use":
		if len(args) < 2 {
			return nil, errors.New("missing profile name")
		}
		return configureUse(ctx, []string{args[1]})
	case "show":
		return configureShow(ctx, args[1:])
	case "list":
		return configureList(ctx, args[1:])
	case "delete":
		if len(args) >= 2 && strings.TrimSpace(args[1]) != "" && !strings.HasPrefix(args[1], "-") {
			return configureDelete(ctx, []string{args[1]})
		}
		return configureDelete(ctx, args[1:])
	default:
		return nil, errors.New("unknown configure profile command: " + args[0])
	}
}

func runConfigureCred(ctx *Context, args []string) (any, error) {
	if len(args) == 0 {
		return nil, &usageError{Text: usageConfigure(), ExitCode: 1}
	}
	if args[0] == "-h" || args[0] == "--help" {
		return nil, &usageError{Text: usageConfigure(), ExitCode: 0}
	}
	switch args[0] {
	case "delete":
		return configureCredDelete(ctx, args[1:])
	default:
		return nil, errors.New("unknown configure cred command: " + args[0])
	}
}
