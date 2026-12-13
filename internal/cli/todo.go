package cli

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/output"
	"github.com/Benjamin-van-Heerden/mem/internal/work"
	"github.com/spf13/cobra"
)

func (a *app) todoCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "todo", Short: "Track standalone matters that need attention"}
	cmd.AddCommand(a.todoNew(), a.todoList(), a.todoShow(), a.todoPriority(), a.todoDelete())
	return cmd
}

var priorityHelp = "Priority: critical (taken up right after onboard), high, medium (the default) or low"

func (a *app) todoNew() *cobra.Command {
	var priority string
	cmd := &cobra.Command{
		Use:   "new <title> [description]",
		Short: "Record a todo",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.project(cmd)
			if err != nil {
				return err
			}
			description := ""
			if len(args) == 2 {
				description = args[1]
			}
			t, err := work.NewTodo(p, args[0], description, priority)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			output.Section(out, "📌 TODO CREATED")
			fmt.Fprintf(out, "Todo: %s (%s)\nPriority: %s\nFile: %s\n", t.Meta.Title, t.Slug, t.Priority(), p.Rel(t.Path))
			return nil
		},
	}
	cmd.Flags().StringVar(&priority, "priority", "", priorityHelp)
	return cmd
}

func (a *app) todoPriority() *cobra.Command {
	return &cobra.Command{
		Use:   "priority <todo> <critical|high|medium|low>",
		Short: "Set a todo's priority and mark it reviewed",
		Long:  "Sets the todo's priority and marks it reviewed. Setting it, even to the same priority, is how a todo is confirmed as still needed after a review. A todo nobody reviews for 14 days is due for review, and from then on it shows one priority level higher for every further 14 days, up to high.",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.project(cmd)
			if err != nil {
				return err
			}
			t, err := work.FindTodo(p, args[0])
			if err != nil {
				return err
			}
			previous := t.PriorityLabel(time.Now())
			if t, err = work.SetTodoPriority(t, args[1]); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			output.Section(out, "📌 TODO PRIORITY")
			fmt.Fprintf(out, "%s (%s): %s → %s. Marked reviewed: it is due for review again in %d days.", t.Meta.Title, t.Slug, previous, t.Priority(), int(work.StaleAfter.Hours()/24))
			if !p.Folder() {
				fmt.Fprint(out, " Commit the change with your next commit.")
			}
			fmt.Fprintln(out)
			return nil
		},
	}
}

func (a *app) todoList() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List open todos",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.project(cmd)
			if err != nil {
				return err
			}
			todos, err := work.Todos(p)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			defer writeUnreadable(out, p)
			output.Section(out, "📌 TODOS")
			if len(todos) == 0 {
				fmt.Fprintln(out, "No open todos.")
				return nil
			}
			rows := [][]string{{"SLUG", "PRIORITY", "AGE", "TITLE"}}
			for _, t := range todos {
				rows = append(rows, []string{t.Slug, t.PriorityLabel(time.Now()), age(t.Meta.Created), t.Meta.Title})
			}
			table(out, rows)
			return nil
		},
	}
}

func (a *app) todoShow() *cobra.Command {
	return &cobra.Command{
		Use:   "show <todo>",
		Short: "Show a todo",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.project(cmd)
			if err != nil {
				return err
			}
			t, err := work.FindTodo(p, args[0])
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			output.Section(out, "📌 TODO: "+t.Meta.Title)
			fmt.Fprintf(out, "Slug: %s\nPriority: %s\nOpened: %s\nLast reviewed: %s\n", t.Slug, t.PriorityLabel(time.Now()), ago(t.Meta.Created), ago(t.LastReviewed().Format(time.RFC3339)))
			if body := strings.TrimSpace(t.Body); body != "" {
				fmt.Fprintf(out, "\n%s\n", body)
			}
			return nil
		},
	}
}

func (a *app) todoDelete() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <todo>",
		Short: "Delete a todo once it is done or no longer relevant",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.project(cmd)
			if err != nil {
				return err
			}
			t, err := work.FindTodo(p, args[0])
			if err != nil {
				return err
			}
			if err := os.Remove(t.Path); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			output.Section(out, "📌 TODO DELETED")
			fmt.Fprintf(out, "Deleted %s (%s).", t.Meta.Title, t.Slug)
			if !p.Folder() {
				fmt.Fprint(out, " Commit the removal with your next commit.")
			}
			fmt.Fprintln(out)
			return nil
		},
	}
}

// ago is age as a time in the past: "today" or "12 days ago".
func ago(timestamp string) string {
	a := age(timestamp)
	if a == "today" || a == "-" {
		return a
	}
	return a + " ago"
}
