package cli

import (
	"context"
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/application"
)

func (r runner) readHistory(ctx context.Context, args []string) error {
	flags := r.flags("build history")
	connection := connectFlagsWithTimeout(flags, buildTimeout)
	id := flags.String("session", "", "явно выбранный session_id")
	if err := parse(flags, args); err != nil {
		return err
	}
	if *id == "" {
		return &UsageError{Err: fmt.Errorf("нужна --session")}
	}
	ctx, cancel := context.WithTimeout(ctx, connection.timeout)
	defer cancel()
	client, err := connection.dial(ctx)
	if err != nil {
		return err
	}
	defer client.Close()
	result, err := client.History(ctx, *id)
	if err != nil {
		return err
	}
	return r.write(result)
}

func (r runner) moveHistory(ctx context.Context, action string, args []string) error {
	flags := r.flags("build " + action)
	connection := connectFlagsWithTimeout(flags, buildTimeout)
	command := application.ApplyBuild{HistoryAction: action}
	flags.StringVar(&command.SessionID, "session", "", "явно выбранный session_id")
	flags.Uint64Var(&command.ExpectedRevision, "revision", 0, "ожидаемая ревизия")
	flags.StringVar(&command.RequestID, "request-id", "", "ID правки для безопасного повтора")
	if err := parse(flags, args); err != nil {
		return err
	}
	if command.SessionID == "" || command.ExpectedRevision == 0 || command.RequestID == "" {
		return &UsageError{Err: fmt.Errorf("нужны --session, положительная --revision и --request-id")}
	}
	ctx, cancel := context.WithTimeout(ctx, connection.timeout)
	defer cancel()
	client, err := connection.dial(ctx)
	if err != nil {
		return err
	}
	defer client.Close()
	result, err := client.Apply(ctx, command)
	if err != nil {
		return err
	}
	return r.write(result)
}
