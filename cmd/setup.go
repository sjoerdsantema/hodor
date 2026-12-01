package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"strings"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/paths"
	"github.com/sjoerdsantema/hodor/internal/safewrite"
	"github.com/sjoerdsantema/hodor/internal/ssotoken"
	"github.com/sjoerdsantema/hodor/internal/ui"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var setupCmd = &cobra.Command{
	Use:   "setup",
	Short: "Set up an SSO portal (sso-session) in the AWS config file",
	Long: `Ask a few questions about your AWS IAM Identity Center (SSO) portal and add
an [sso-session NAME] section for it to the AWS config file (backed up to
<config>.hodor-backup-<timestamp> first). Then sign in and generate a profile
for every account and role with ` + "`hodor sync`" + `.

hodor offers this automatically when it finds no SSO profiles and no
sso-sessions in the AWS config file.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if !interactiveTerminal() {
			return errors.New("hodor setup asks questions and needs a terminal")
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		configPath := paths.AWSConfigFile()
		sess, region, err := askAndWriteSession(configPath)
		if err != nil {
			return err
		}
		return loginAndSync(ctx, configPath, sess, region)
	},
}

func init() {
	rootCmd.AddCommand(setupCmd)
}

// promptIn is the shared stdin reader for setup questions, so buffered
// input is never lost between prompts.
var promptIn = bufio.NewReader(os.Stdin)

// errSetupDeclined is returned by the prompts when the user answers no.
var errSetupDeclined = errors.New("SSO setup cancelled")

// interactiveTerminal reports whether hodor can ask questions: stdin and
// stderr are terminals (stdout may be captured by the shell wrapper).
func interactiveTerminal() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
}

// needsSSOSetup reports whether the AWS config file has nothing SSO in it:
// it is missing, or holds neither SSO profiles nor sso-sessions. A config
// file that cannot be parsed does not count; its error is reported as is.
func needsSSOSetup(configPath string) bool {
	if _, err := os.Stat(configPath); errors.Is(err, fs.ErrNotExist) {
		return true
	}
	sessions, err := awsconfig.LoadSessions(configPath)
	if err != nil {
		return false
	}
	profiles, err := awsconfig.Load(configPath)
	if err != nil {
		return false
	}
	return len(sessions) == 0 && len(profiles) == 0
}

// offerSSOSetup asks to set up an sso-session when the config has no SSO
// setup at all and a terminal is available. ok is false (with a nil error)
// when there is nothing to offer or the user declines; the caller then
// reports its own error. region is the region chosen for generated profiles.
func offerSSOSetup(configPath string) (sess awsconfig.Session, region string, ok bool, err error) {
	if !needsSSOSetup(configPath) || !interactiveTerminal() {
		return awsconfig.Session{}, "", false, nil
	}
	fmt.Fprintf(os.Stderr, "%s no SSO profile is set up in %s yet.\n", ui.Prefix(), configPath)
	if !askYesNo("Set one up now? [Y/n] ") {
		fmt.Fprintf(os.Stderr, "Not changed. Run %s whenever you're ready.\n", ui.Code("hodor setup"))
		return awsconfig.Session{}, "", false, nil
	}
	sess, region, err = askAndWriteSession(configPath)
	if err != nil {
		return awsconfig.Session{}, "", false, err
	}
	return sess, region, true, nil
}

// askAndWriteSession asks the setup questions and writes the sso-session.
// It returns the session and the region chosen for generated profiles.
func askAndWriteSession(configPath string) (awsconfig.Session, string, error) {
	existing, err := existingSessionNames(configPath)
	if err != nil {
		return awsconfig.Session{}, "", err
	}

	fmt.Fprintf(os.Stderr, "\n%s\n", ui.Bold("Set up an AWS IAM Identity Center (SSO) portal"))
	fmt.Fprintln(os.Stderr, ui.Dim("Your administrator can give you these; the start URL is the link you open to see your AWS accounts."))
	fmt.Fprintln(os.Stderr)

	startURL, err := ask("SSO start URL (e.g. https://my-org.awsapps.com/start)", "", normalizeStartURL)
	if err != nil {
		return awsconfig.Session{}, "", err
	}
	ssoRegion, err := ask("SSO region (where IAM Identity Center runs, e.g. eu-west-1)", guessRegion(), validateRegion)
	if err != nil {
		return awsconfig.Session{}, "", err
	}
	name, err := ask("Name for this sso-session", defaultSessionName(startURL), func(s string) (string, error) {
		if !sessionNameRe.MatchString(s) {
			return "", errors.New("use letters, digits, '.', '_' or '-'")
		}
		if existing[s] {
			return "", fmt.Errorf("an [sso-session %s] already exists in %s", s, configPath)
		}
		return s, nil
	})
	if err != nil {
		return awsconfig.Session{}, "", err
	}
	region, err := ask("Default region for your profiles", ssoRegion, validateRegion)
	if err != nil {
		return awsconfig.Session{}, "", err
	}

	section := fmt.Sprintf("[sso-session %s]\nsso_start_url = %s\nsso_region = %s\nsso_registration_scopes = sso:account:access\n",
		name, startURL, ssoRegion)
	fmt.Fprintf(os.Stderr, "\nhodor will add this to %s:\n\n%s\n", configPath, indent(section))
	if !askYesNo("Write it? [Y/n] ") {
		return awsconfig.Session{}, "", errSetupDeclined
	}
	backup, err := appendToConfig(configPath, section)
	if err != nil {
		return awsconfig.Session{}, "", err
	}
	if backup != "" {
		fmt.Fprintf(os.Stderr, "Backup: %s\n", backup)
	}
	fmt.Fprintf(os.Stderr, "%s %s\n", ui.Prefix(), ui.Success("added [sso-session "+name+"] to "+configPath))

	return awsconfig.Session{
		Name:      name,
		StartURL:  startURL,
		SSORegion: ssoRegion,
		Scopes:    []string{"sso:account:access"},
	}, region, nil
}

// loginAndSync signs in to the new sso-session and generates its profiles.
func loginAndSync(ctx context.Context, configPath string, sess awsconfig.Session, region string) error {
	fmt.Fprintf(os.Stderr, "\nNext: sign in to %s in your browser and create a profile for every account and role.\n", sess.StartURL)
	if !askYesNo("Continue? [Y/n] ") {
		fmt.Fprintf(os.Stderr, "Later, run %s and then %s.\n", ui.Code("hodor login"), ui.Code("hodor sync"))
		return nil
	}
	if err := ensureSessionLogin(ctx, sess); err != nil {
		return err
	}
	return runSync(ctx, configPath, sess, region, false, false, false)
}

// ensureSessionLogin runs the device login for sess unless a valid token is
// already cached.
func ensureSessionLogin(ctx context.Context, sess awsconfig.Session) error {
	target := ssotoken.TargetForSession(sess)
	if _, err := ssotoken.GetValidTokenFor(ctx, target); err == nil {
		return nil
	}
	_, err := ssotoken.Login(ctx, target, ssotoken.LoginOptions{Out: os.Stderr})
	if ctx.Err() != nil {
		return fmt.Errorf("login cancelled")
	}
	return err
}

// ask prompts on stderr until check accepts the answer. An empty answer
// takes def when there is one. EOF cancels.
func ask(question, def string, check func(string) (string, error)) (string, error) {
	for {
		if def != "" {
			fmt.Fprintf(os.Stderr, "%s %s: ", question, ui.Dim("["+def+"]"))
		} else {
			fmt.Fprintf(os.Stderr, "%s: ", question)
		}
		line, err := promptIn.ReadString('\n')
		answer := strings.TrimSpace(line)
		if err != nil && answer == "" {
			fmt.Fprintln(os.Stderr)
			return "", errSetupDeclined
		}
		if answer == "" {
			answer = def
		}
		if answer == "" {
			continue
		}
		v, cerr := check(answer)
		if cerr == nil {
			return v, nil
		}
		ui.Warnf(os.Stderr, "%v", cerr)
	}
}

// askYesNo asks a [Y/n] question; empty means yes.
func askYesNo(prompt string) bool {
	fmt.Fprint(os.Stderr, prompt)
	line, err := promptIn.ReadString('\n')
	if err != nil && line == "" {
		fmt.Fprintln(os.Stderr)
		return false
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y", "yes":
		return true
	}
	return false
}

var (
	regionRe      = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-\d+$`)
	sessionNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

func validateRegion(s string) (string, error) {
	s = strings.ToLower(s)
	if !regionRe.MatchString(s) {
		return "", fmt.Errorf("%q does not look like an AWS region (e.g. eu-west-1)", s)
	}
	return s, nil
}

// normalizeStartURL accepts a full start URL, a host, or just the portal
// name ("my-org" → https://my-org.awsapps.com/start).
func normalizeStartURL(s string) (string, error) {
	if !strings.Contains(s, "://") {
		if !strings.Contains(s, ".") && !strings.Contains(s, "/") {
			s += ".awsapps.com/start"
		}
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("%q is not a valid URL", s)
	}
	if u.Scheme != "https" {
		return "", errors.New("the start URL must use https")
	}
	if strings.HasSuffix(u.Host, ".awsapps.com") && strings.Trim(u.Path, "/") == "" {
		u.Path = "/start"
	}
	return u.String(), nil
}

// defaultSessionName derives a session name from the portal host
// (https://my-org.awsapps.com/start → my-org).
func defaultSessionName(startURL string) string {
	u, err := url.Parse(startURL)
	if err != nil {
		return "sso"
	}
	name := strings.SplitN(u.Hostname(), ".", 2)[0]
	if !sessionNameRe.MatchString(name) {
		return "sso"
	}
	return name
}

// guessRegion suggests a region from the environment, if any.
func guessRegion() string {
	for _, k := range []string{"AWS_REGION", "AWS_DEFAULT_REGION"} {
		if r, err := validateRegion(os.Getenv(k)); err == nil {
			return r
		}
	}
	return ""
}

func existingSessionNames(configPath string) (map[string]bool, error) {
	names := map[string]bool{}
	if _, err := os.Stat(configPath); errors.Is(err, fs.ErrNotExist) {
		return names, nil
	}
	sessions, err := awsconfig.LoadSessions(configPath)
	if err != nil {
		return nil, err
	}
	for _, s := range sessions {
		names[s.Name] = true
	}
	return names, nil
}

// appendToConfig appends section to the AWS config file (creating it when
// missing), keeping a backup of the old file.
func appendToConfig(configPath, section string) (string, error) {
	old, err := os.ReadFile(configPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("reading AWS config file: %w", err)
	}
	var b strings.Builder
	b.Write(old)
	if len(old) > 0 {
		if !strings.HasSuffix(string(old), "\n") {
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	b.WriteString(section)
	return safewrite.ReplaceWithBackup(configPath, []byte(b.String()))
}

func indent(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		lines[i] = "  " + l
	}
	return strings.Join(lines, "\n") + "\n"
}
