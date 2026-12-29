package cli

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"

	"github.com/datapointchris/meso/cli/internal/api"
)

// exportFormats is the set --format accepts. It is a list rather than a bool so
// that adding JSON is a new entry here, not a second flag competing with --csv.
var exportFormats = []string{"csv"}

func newMovementsCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "movements",
		Short: "Browse and manage the movement library",
		Long: "The unified library of exercises, stretches, and yoga poses. List and\n" +
			"filter, inspect a movement's how-to/cues/faults and muscles, and create,\n" +
			"edit, or delete entries.",
		Example: "  meso movements list --kind stretch                   # every stretch in the library\n" +
			"  meso movements show \"front squat\"                    # how-to, cues, faults and muscles\n" +
			"  meso movements create \"Front Squat\" --kind exercise  # add one to the library",
	})
	// show goes through resolveIDOrName, which answers a miss with computed
	// candidates and never reaches the classifier. These reach the other verbs.
	withNotFoundHints(cmd, hintMovements)
	cmd.AddCommand(
		newMovementsListCommand(),
		newMovementsShowCommand(),
		newMovementsCreateCommand(),
		newMovementsUpdateCommand(),
		newMovementsDeleteCommand(),
		newMovementsExportCommand(),
		newMovementsMusclesCommand(),
		newMovementsRelatedCommand(),
	)
	return cmd
}

// newMovementsMusclesCommand lists the muscle vocabulary. `create --muscle` and
// `list --muscle` both address names from a fixed lookup, and without this the only
// way to learn them is to read the API's seed source.
func newMovementsMusclesCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "muscles",
		Short: "List the muscle vocabulary --muscle accepts",
		Example: "  meso movements muscles         # the names --muscle accepts\n" +
			"  meso movements muscles --json  # the same, for a script",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			muscles, err := client.ListMuscles(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), muscles)
			}
			printMusclesTable(cmd.OutOrStdout(), muscles)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output muscles as JSON to stdout")
	return cmd
}

func printMusclesTable(out io.Writer, muscles []api.Muscle) {
	out = terminalWriter{out}
	if len(muscles) == 0 {
		_, _ = fmt.Fprintln(out, "No muscles defined.")
		return
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "MUSCLE\tREGION")
	for _, m := range muscles {
		_, _ = fmt.Fprintf(w, "%s\t%s\n", m.Name, m.Region)
	}
	_ = w.Flush()
}

// newMovementsRelatedCommand groups the relationship sub-commands: add / remove a
// directional relationship (alternate, antagonist, ...) between two movements.
func newMovementsRelatedCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "related",
		Short: "Manage a movement's relationships (alternates, antagonists, ...)",
		Long: "Relate one movement to another so the swap-alternate flow can offer it.\n" +
			"Kinds: alternate | antagonist | progression | regression | see_also.",
		Example: "  meso movements related add 3 8 --kind alternate     # offer movement 8 as a swap for 3\n" +
			"  meso movements related remove 3 8 --kind alternate  # stop offering it",
	})
	cmd.AddCommand(newMovementsRelatedAddCommand(), newMovementsRelatedRemoveCommand())
	return cmd
}

func newMovementsRelatedAddCommand() *cobra.Command {
	var kind string
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "add <movement-id> <related-id> --kind <kind>",
		Short:   "Relate a movement to another",
		Example: "  meso movements related add 3 8 --kind alternate  # offer movement 8 as a swap for 3",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := api.ParseID(args[0])
			if err != nil {
				return goclikit.UsageError(err)
			}
			relatedID, err := api.ParseID(args[1])
			if err != nil {
				return goclikit.UsageError(err)
			}
			if kind == "" {
				return goclikit.UsageError(fmt.Errorf("--kind is required (alternate|antagonist|progression|regression|see_also)"))
			}

			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			movement, err := client.AddRelated(cmd.Context(), id, api.RelationshipInput{
				RelatedMovementID: relatedID, RelationshipKind: kind,
			})
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), movement)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Related movement %d --%s--> %d.\n", id, kind, relatedID)
			return nil
		},
	}
	cmd.Flags().StringVar(&kind, "kind", "", "Relationship kind (alternate|antagonist|progression|regression|see_also)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated movement as JSON")
	return cmd
}

func newMovementsRelatedRemoveCommand() *cobra.Command {
	var kind string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "remove <movement-id> <related-id> [--kind <kind>]",
		Short: "Remove a relationship (omit --kind to remove every kind between the pair)",
		Example: "  meso movements related remove 3 8 --kind alternate  # stop offering 8 as a swap for 3\n" +
			"  meso movements related remove 3 8                   # unrelate the pair entirely",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := api.ParseID(args[0])
			if err != nil {
				return goclikit.UsageError(err)
			}
			relatedID, err := api.ParseID(args[1])
			if err != nil {
				return goclikit.UsageError(err)
			}

			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			movement, err := client.RemoveRelated(cmd.Context(), id, relatedID, kind)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), movement)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Removed relationship from movement %d to %d.\n", id, relatedID)
			return nil
		},
	}
	cmd.Flags().StringVar(&kind, "kind", "", "Only remove this kind (default: all kinds between the pair)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated movement as JSON")
	return cmd
}

// movementFilterFlags binds the shared list/export filter flags onto a command
// and returns a builder that reads them back (favorite is tri-state via Changed).
func movementFilterFlags(cmd *cobra.Command) func() api.MovementFilter {
	var (
		kind, loadMode, tag, equip, muscle, region, search string
		favorite                                           bool
	)
	f := cmd.Flags()
	f.StringVar(&kind, "kind", "", "Only this kind (exercise|stretch|yoga_pose)")
	f.StringVar(&loadMode, "load-mode", "", "Only this load mode (weighted|bodyweight|timed|assisted)")
	f.StringVar(&tag, "tag", "", "Only movements carrying this tag")
	f.StringVar(&equip, "equipment", "", "Only movements using this equipment")
	f.StringVar(&muscle, "muscle", "", "Only movements hitting this muscle")
	f.StringVar(&region, "region", "", "Only movements in this muscle region (e.g. posterior)")
	f.StringVar(&search, "search", "", "Match name or tags, case-insensitively")
	f.BoolVar(&favorite, "favorite", false, "Only favorites (use --favorite=false for non-favorites)")

	return func() api.MovementFilter {
		filter := api.MovementFilter{
			Kind: kind, LoadMode: loadMode, Tag: tag, Equipment: equip,
			Muscle: muscle, Region: region, Search: search,
		}
		if cmd.Flags().Changed("favorite") {
			filter.Favorite = &favorite
		}
		return filter
	}
}

func newMovementsListCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list [flags]",
		Short: "List movements, optionally filtered",
		Example: "  meso movements list                                       # the whole library\n" +
			"  meso movements list --kind stretch                        # only the stretches\n" +
			"  meso movements list --load-mode bodyweight                # what needs no equipment load\n" +
			"  meso movements list --region posterior --favorite --json  # favorites for the back of the body, for a script",
		Args: cobra.NoArgs,
	}
	readFilter := movementFilterFlags(cmd)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output movements as JSON to stdout")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		client, err := newAPIClient(cmd.Context())
		if err != nil {
			return handleAPIError(err)
		}
		movements, err := client.ListMovements(cmd.Context(), readFilter())
		if err != nil {
			return handleAPIError(err)
		}
		if asJSON {
			return encodeJSON(cmd.OutOrStdout(), movements)
		}
		printMovementsTable(cmd.OutOrStdout(), movements)
		return nil
	}
	return cmd
}

// movementResolver wires the movement resource into resolveIDOrName.
func movementResolver(client *api.Client) nameResolver[api.Movement] {
	return nameResolver[api.Movement]{
		noun:        "movement",
		createFlags: "--kind exercise",
		get:         client.GetMovement,
		search: func(ctx context.Context, q string) ([]api.Movement, error) {
			return client.ListMovements(ctx, api.MovementFilter{Search: q})
		},
		ref: func(m api.Movement) nameRef { return nameRef{ID: m.ID, Name: m.Name} },
	}
}

func newMovementsShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show <id-or-name>",
		Short: "Show a movement's full detail, by id or by name",
		Long: "Show one movement whole. The argument is an id, or a name to search for —\n" +
			"an exact name wins outright, and a partial name resolves when it matches\n" +
			"one movement. A name matching several comes back as one ready-to-run\n" +
			"command per match; a name matching none offers to create it.\n\n" +
			"`edit` and `delete` still take an id. A movement's name is accepted where\n" +
			"a command reads and never where it writes, because a name that narrows to\n" +
			"the wrong movement costs a wrong screen on a read and a wrong row on a\n" +
			"write.",
		Example: "  meso movements show 1                # one movement by its id\n" +
			"  meso movements show \"front squat\"    # the same, by its name\n" +
			"  meso movements show squat --json     # a partial name, for a script",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			movement, err := resolveIDOrName(cmd.Context(), cmd, args[0], asJSON, movementResolver(client))
			if err != nil {
				return err
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), movement)
			}
			printMovementDetail(cmd.OutOrStdout(), movement)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the movement as JSON to stdout")
	return cmd
}

// movementWriteFlags are the fields settable on create and edit. Pointers stay
// nil unless the flag was changed, so edit sends only what the user touched.
type movementWriteFlags struct {
	name         string
	kind         string
	loadMode     string
	tags         []string
	equipment    []string
	muscles      []string
	howTo        string
	formCues     string
	commonFaults string
	sanskrit     string
	defaultReps  string
	sourceURL    string
	sourceName   string
	favorite     bool
	measurable   bool
	rating       int
	defaultSets  int
	defaultHold  int
}

func bindMovementWriteFlags(cmd *cobra.Command, w *movementWriteFlags) {
	f := cmd.Flags()
	f.StringVar(&w.kind, "kind", "", "Movement kind (exercise|stretch|yoga_pose)")
	f.StringVar(&w.loadMode, "load-mode", "",
		"How it is loaded (weighted|bodyweight|timed|assisted); decides whether the logging "+
			"screen asks for a weight, and is inferred from --kind and --equipment when omitted")
	f.StringArrayVar(&w.tags, "tag", nil, "A 'good for' tag (repeatable)")
	f.StringArrayVar(&w.equipment, "equipment", nil, "Equipment used (repeatable)")
	f.StringArrayVar(&w.muscles, "muscle", nil, "A muscle tag as name[:role] (role primary|secondary, default primary; repeatable)")
	f.StringVar(&w.howTo, "how-to", "", "How to perform it (markdown)")
	f.StringVar(&w.formCues, "form-cues", "", "Form cues (markdown)")
	f.StringVar(&w.commonFaults, "common-faults", "", "Common faults (markdown)")
	f.StringVar(&w.sanskrit, "sanskrit", "", "Sanskrit name (yoga poses)")
	f.StringVar(&w.defaultReps, "default-reps", "", "Default rep scheme (e.g. 4–6, AMRAP, 30s)")
	f.StringVar(&w.sourceURL, "source-url", "", "Where it came from (URL)")
	f.StringVar(&w.sourceName, "source-name", "", "Where it came from (name)")
	f.BoolVar(&w.favorite, "favorite", false, "Mark as a favorite")
	f.BoolVar(&w.measurable, "measurable-rom", false, "Its ROM is worth tracking as a measurement")
	f.IntVar(&w.rating, "rating", 0, "Rating 1–5")
	f.IntVar(&w.defaultSets, "default-sets", 0, "Default set count")
	f.IntVar(&w.defaultHold, "default-hold", 0, "Default hold in seconds (stretches/poses)")
}

func newMovementsCreateCommand() *cobra.Command {
	var w movementWriteFlags
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "create <name> --kind <kind> [flags]",
		Short: "Create a movement",
		Example: "  meso movements create \"Front Squat\" --kind exercise --tag legs --muscle quads:primary --muscle glutes:secondary\n" +
			"      # add a lift to the library, with the muscles it works",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if w.kind == "" {
				return goclikit.UsageError(fmt.Errorf("--kind is required"))
			}
			muscles, err := parseMuscleFlags(w.muscles)
			if err != nil {
				return goclikit.UsageError(err)
			}
			in := api.MovementCreate{
				Name:          args[0],
				MovementKind:  w.kind,
				LoadMode:      w.loadMode,
				Favorite:      w.favorite,
				MeasurableROM: w.measurable,
				Tags:          w.tags,
				Equipment:     w.equipment,
				HowTo:         w.howTo,
				FormCues:      w.formCues,
				CommonFaults:  w.commonFaults,
				Muscles:       muscles,
			}
			f := cmd.Flags()
			if f.Changed("rating") {
				in.Rating = &w.rating
			}
			if f.Changed("default-sets") {
				in.DefaultSets = &w.defaultSets
			}
			if f.Changed("default-hold") {
				in.DefaultHoldSeconds = &w.defaultHold
			}
			if f.Changed("default-reps") {
				in.DefaultReps = &w.defaultReps
			}
			if f.Changed("sanskrit") {
				in.SanskritName = &w.sanskrit
			}
			if f.Changed("source-url") {
				in.SourceURL = &w.sourceURL
			}
			if f.Changed("source-name") {
				in.SourceName = &w.sourceName
			}

			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			movement, err := client.CreateMovement(cmd.Context(), in)
			if err != nil {
				return handleAPIError(err)
			}
			return echoMovement(cmd.OutOrStdout(), movement, asJSON, "Created")
		},
	}
	bindMovementWriteFlags(cmd, &w)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the created movement as JSON")
	return cmd
}

func newMovementsUpdateCommand() *cobra.Command {
	var w movementWriteFlags
	var asJSON bool
	cmd := &cobra.Command{
		Use:        "edit <id> [flags]",
		SuggestFor: []string{"update"},
		Short:      "Change a movement's fields (only the flags you pass change)",
		Example: "  meso movements edit 3 --favorite                              # star it\n" +
			"  meso movements edit 3 --tag mobility --muscle glutes:primary  # retag it and set its muscles\n" +
			"  meso movements edit 37 --name \"Straight-Arm Pulldown\"         # rename it",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := api.ParseID(args[0])
			if err != nil {
				return goclikit.UsageError(err)
			}
			patch, err := buildMovementPatch(cmd, &w)
			if err != nil {
				return goclikit.UsageError(err)
			}
			if len(patch) == 0 {
				return errNothingToChange(cmd)
			}

			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			movement, err := client.UpdateMovement(cmd.Context(), id, patch)
			if err != nil {
				return handleAPIError(err)
			}
			return echoMovement(cmd.OutOrStdout(), movement, asJSON, "Updated")
		},
	}
	bindMovementWriteFlags(cmd, &w)
	// Only edit takes --name; on create the name is the positional argument.
	// Renaming matters because a movement's name can turn out to over-specify it —
	// "Eccentric Straight-Arm Pulldown" named a prescription, not a movement.
	cmd.Flags().StringVar(&w.name, "name", "", "Rename the movement (must stay unique)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the updated movement as JSON")
	return cmd
}

// buildMovementPatch assembles the update body from only the flags the user
// changed, so omitted fields are left untouched server-side.
func buildMovementPatch(cmd *cobra.Command, w *movementWriteFlags) (map[string]any, error) {
	f := cmd.Flags()
	patch := map[string]any{}
	if f.Changed("name") {
		patch["name"] = w.name
	}
	if f.Changed("kind") {
		patch["movement_kind"] = w.kind
	}
	if f.Changed("load-mode") {
		patch["load_mode"] = w.loadMode
	}
	if f.Changed("favorite") {
		patch["favorite"] = w.favorite
	}
	if f.Changed("measurable-rom") {
		patch["measurable_rom"] = w.measurable
	}
	if f.Changed("tag") {
		patch["tags"] = w.tags
	}
	if f.Changed("equipment") {
		patch["equipment"] = w.equipment
	}
	if f.Changed("how-to") {
		patch["how_to"] = w.howTo
	}
	if f.Changed("form-cues") {
		patch["form_cues"] = w.formCues
	}
	if f.Changed("common-faults") {
		patch["common_faults"] = w.commonFaults
	}
	if f.Changed("rating") {
		patch["rating"] = w.rating
	}
	if f.Changed("default-sets") {
		patch["default_sets"] = w.defaultSets
	}
	if f.Changed("default-hold") {
		patch["default_hold_seconds"] = w.defaultHold
	}
	if f.Changed("default-reps") {
		patch["default_reps"] = w.defaultReps
	}
	if f.Changed("sanskrit") {
		patch["sanskrit_name"] = w.sanskrit
	}
	if f.Changed("source-url") {
		patch["source_url"] = w.sourceURL
	}
	if f.Changed("source-name") {
		patch["source_name"] = w.sourceName
	}
	if f.Changed("muscle") {
		muscles, err := parseMuscleFlags(w.muscles)
		if err != nil {
			return nil, err
		}
		patch["muscles"] = muscles
	}
	return patch, nil
}

func newMovementsDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete <id>",
		Short: "Delete a movement",
		Example: "  meso movements delete 12        # asks before deleting\n" +
			"  meso movements delete 12 --yes  # from a script, with no prompt",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := api.ParseID(args[0])
			if err != nil {
				return goclikit.UsageError(err)
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			if !yes {
				movement, err := client.GetMovement(cmd.Context(), id)
				if err != nil {
					return handleAPIError(err)
				}
				ok, confirmErr := confirm(cmd, fmt.Sprintf("Delete %q (id %d)?", movement.Name, id))
				if confirmErr != nil {
					return confirmErr
				}
				if !ok {
					_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Aborted.")
					return nil
				}
			}
			if err := client.DeleteMovement(cmd.Context(), id); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted movement %d.\n", id)
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Skip the confirmation prompt")
	return cmd
}

func newMovementsExportCommand() *cobra.Command {
	var format string
	cmd := &cobra.Command{
		Use:   "export [flags]",
		Short: "Export the movement library to stdout",
		Long: "Export the movement library, optionally filtered, in a portable format.\n" +
			"--format picks the format, and its help lists the formats this build writes.",
		Example: "  meso movements export > movements.csv  # the whole library into a spreadsheet file\n" +
			"  meso movements export --kind exercise  # only the exercises\n" +
			"  meso movements export --format csv     # name the format, for a script that pins it",
		Args: cobra.NoArgs,
	}
	readFilter := movementFilterFlags(cmd)
	cmd.Flags().StringVar(&format, "format", "csv", "Output format ("+strings.Join(exportFormats, "|")+")")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if !slices.Contains(exportFormats, format) {
			return goclikit.UsageError(fmt.Errorf("unknown format %q — valid formats are %s", format, strings.Join(exportFormats, ", ")))
		}
		client, err := newAPIClient(cmd.Context())
		if err != nil {
			return handleAPIError(err)
		}
		movements, err := client.ListMovements(cmd.Context(), readFilter())
		if err != nil {
			return handleAPIError(err)
		}
		return writeMovementsCSV(cmd.OutOrStdout(), movements)
	}
	return cmd
}

// parseMuscleFlags turns "name[:role]" strings into muscle inputs, defaulting to
// the primary role and validating role values up front.
func parseMuscleFlags(raw []string) ([]api.MuscleInput, error) {
	out := make([]api.MuscleInput, 0, len(raw))
	for _, r := range raw {
		name := r
		role := "primary"
		if before, after, found := strings.Cut(r, ":"); found {
			name = before
			role = after
		}
		name = strings.TrimSpace(name)
		role = strings.TrimSpace(role)
		if name == "" {
			return nil, fmt.Errorf("empty muscle name in %q", r)
		}
		if role != "primary" && role != "secondary" {
			return nil, fmt.Errorf("invalid role %q in %q: want primary or secondary", role, r)
		}
		out = append(out, api.MuscleInput{Muscle: name, Role: role})
	}
	return out, nil
}

func echoMovement(out io.Writer, m api.Movement, asJSON bool, verb string) error {
	if asJSON {
		return encodeJSON(out, m)
	}
	_, _ = fmt.Fprintf(terminalWriter{out}, "%s movement %d: %s\n", verb, m.ID, m.Name)
	return nil
}

func printMovementsTable(out io.Writer, movements []api.Movement) {
	out = terminalWriter{out}
	if len(movements) == 0 {
		_, _ = fmt.Fprintln(out, "No movements match. `meso movements list` lists every one, and\n"+
			"`meso movements create <name> --kind <kind>` adds one.")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tNAME\tKIND\tFAV\tPRIMARY MUSCLES\tTAGS")
	for _, m := range movements {
		_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\n",
			m.ID, m.Name, m.MovementKind, yesNo(m.Favorite),
			orDash(strings.Join(m.PrimaryMuscles(), ", ")), orDash(strings.Join(m.Tags, ", ")))
	}
	_ = tw.Flush()
}

func printMovementDetail(out io.Writer, m api.Movement) {
	out = terminalWriter{out}
	_, _ = fmt.Fprintf(out, "%s  (#%d)\n", m.Name, m.ID)
	row := func(label, value string) { _, _ = fmt.Fprintf(out, "  %-15s %s\n", label+":", value) }
	row("kind", m.MovementKind)
	row("load mode", m.LoadMode)
	row("favorite", map[bool]string{true: "yes", false: "no"}[m.Favorite])
	if m.Rating != nil {
		row("rating", strconv.Itoa(*m.Rating)+"/5")
	}
	row("tags", orDash(strings.Join(m.Tags, ", ")))
	row("equipment", orDash(strings.Join(m.Equipment, ", ")))
	if len(m.Muscles) > 0 {
		parts := make([]string, 0, len(m.Muscles))
		for _, mm := range m.Muscles {
			parts = append(parts, fmt.Sprintf("%s (%s, %s)", mm.Muscle, mm.Role, mm.Region))
		}
		row("muscles", strings.Join(parts, ", "))
	}
	if m.SanskritName != nil {
		row("sanskrit", *m.SanskritName)
	}
	if m.DefaultSets != nil || m.DefaultReps != nil {
		row("default scheme", fmt.Sprintf("%s sets × %s", orDashIntPtr(m.DefaultSets), orDashPtr(m.DefaultReps)))
	}
	if m.DefaultHoldSeconds != nil {
		row("default hold", strconv.Itoa(*m.DefaultHoldSeconds)+"s")
	}
	if m.MeasurableROM {
		row("measurable ROM", "yes")
	}
	if m.SourceName != nil || m.SourceURL != nil {
		row("source", strings.TrimSpace(orDashPtr(m.SourceName)+" "+orDashPtr(m.SourceURL)))
	}
	section := func(title, body string) {
		if strings.TrimSpace(body) == "" {
			return
		}
		_, _ = fmt.Fprintf(out, "\n%s:\n%s\n", title, body)
	}
	section("How to", m.HowTo)
	section("Form cues", m.FormCues)
	section("Common faults", m.CommonFaults)

	if len(m.Related) > 0 {
		_, _ = fmt.Fprintln(out, "\nRelated:")
		for _, rel := range m.Related {
			_, _ = fmt.Fprintf(out, "  %-12s %s (#%d)\n", rel.RelationshipKind, rel.Name, rel.ID)
		}
	}
}

func writeMovementsCSV(out io.Writer, movements []api.Movement) error {
	w := csv.NewWriter(out)
	header := []string{
		"id", "name", "kind", "favorite", "rating", "tags", "equipment",
		"primary_muscles", "secondary_muscles", "default_sets", "default_reps",
		"default_hold_seconds", "sanskrit_name", "measurable_rom", "source_name", "source_url",
	}
	if err := w.Write(header); err != nil {
		return err
	}
	for _, m := range movements {
		record := []string{
			strconv.FormatInt(m.ID, 10), m.Name, m.MovementKind, strconv.FormatBool(m.Favorite),
			orDashIntPtr(m.Rating), strings.Join(m.Tags, "; "), strings.Join(m.Equipment, "; "),
			strings.Join(m.PrimaryMuscles(), "; "), strings.Join(m.SecondaryMuscles(), "; "),
			orDashIntPtr(m.DefaultSets), orDashPtr(m.DefaultReps), orDashIntPtr(m.DefaultHoldSeconds),
			orDashPtr(m.SanskritName), strconv.FormatBool(m.MeasurableROM),
			orDashPtr(m.SourceName), orDashPtr(m.SourceURL),
		}
		if err := w.Write(record); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}
