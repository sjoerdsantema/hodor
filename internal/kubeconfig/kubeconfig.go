// Package kubeconfig pins the AWS profile of EKS exec credentials in a
// kubeconfig file.
//
// `aws eks update-kubeconfig --profile X` writes the profile as an
// AWS_PROFILE env var on the exec plugin. The AWS CLI ranks
// AWS_ACCESS_KEY_ID & co. above AWS_PROFILE, so once `hodor <profile>`
// exports static credentials, every cluster gets a token for the assumed
// role instead of its own profile. An explicit --profile argument ranks
// above environment credentials, so Pin moves the profile there.
package kubeconfig

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"go.yaml.in/yaml/v3"
)

// Status says what Pin did with one users[] entry.
type Status int

const (
	// Pinned: AWS_PROFILE was moved from env to a --profile argument.
	Pinned Status = iota
	// Remapped: the profile (from env or an existing --profile) did not
	// exist and was replaced by the matching profile the Resolver returned.
	Remapped
	// AlreadyPinned: the args already contain --profile.
	AlreadyPinned
	// NoProfile: an `aws eks get-token` entry without AWS_PROFILE; it uses
	// whatever credentials the shell has.
	NoProfile
)

// Entry is one `aws eks get-token` exec user found in the kubeconfig.
type Entry struct {
	User    string
	Profile string // the profile the entry uses after Pin
	From    string // the old AWS_PROFILE value, for Remapped
	Status  Status
}

// Resolver maps a profile name from the kubeconfig to the profile to pin.
// ok is false when no usable profile was found; the name is then pinned
// unchanged.
type Resolver func(profile string) (name string, ok bool)

// Report lists the entries Pin looked at. Users whose exec command is not
// `aws eks get-token` are not listed.
type Report struct {
	Entries []Entry
	Changed bool
}

// Pin rewrites every users[].user.exec entry that runs `aws eks get-token`
// with an AWS_PROFILE env var: the profile becomes a leading
// `--profile <name>` argument and the env var is removed (the env list
// too, when it ends up empty). resolve (may be nil) can swap a missing
// profile for an existing one. Key order and comments are kept.
func Pin(data []byte, resolve Resolver) ([]byte, Report, error) {
	var rep Report
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, rep, fmt.Errorf("parsing kubeconfig: %w", err)
	}
	if len(doc.Content) == 0 {
		return data, rep, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, rep, fmt.Errorf("parsing kubeconfig: top level is not a mapping")
	}
	users := mapGet(root, "users")
	if users == nil || users.Kind != yaml.SequenceNode {
		return data, rep, nil
	}
	for _, u := range users.Content {
		exec := mapGet(mapGet(u, "user"), "exec")
		if !isEKSGetToken(exec) {
			continue
		}
		e := Entry{User: scalar(mapGet(u, "name"))}
		args := mapGet(exec, "args")
		envIdx, profile := findEnv(mapGet(exec, "env"), "AWS_PROFILE")
		switch {
		case hasArg(args, "--profile"):
			e.Status = AlreadyPinned
			e.Profile = argValue(args, "--profile")
			if resolve != nil {
				if name, ok := resolve(e.Profile); ok && name != e.Profile {
					setArgValue(args, "--profile", name)
					e.Status, e.From, e.Profile = Remapped, e.Profile, name
					rep.Changed = true
				}
			}
		case envIdx < 0:
			e.Status = NoProfile
		default:
			e.Status = Pinned
			e.Profile = profile
			if resolve != nil {
				if name, ok := resolve(profile); ok && name != profile {
					e.Status, e.From, e.Profile = Remapped, profile, name
				}
			}
			args.Content = append([]*yaml.Node{str("--profile"), str(e.Profile)}, args.Content...)
			env := mapGet(exec, "env")
			env.Content = append(env.Content[:envIdx], env.Content[envIdx+1:]...)
			if len(env.Content) == 0 {
				mapDelete(exec, "env")
			}
			rep.Changed = true
		}
		rep.Entries = append(rep.Entries, e)
	}
	if !rep.Changed {
		return data, rep, nil
	}
	out, err := encode(&doc)
	return out, rep, err
}

func encode(doc *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	enc.CompactSeqIndent() // kubectl style: "- " at the parent key's column
	if err := enc.Encode(doc); err != nil {
		return nil, fmt.Errorf("encoding kubeconfig: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// MatchProfile returns a Resolver over the profiles in the AWS config. A
// name that exists resolves to itself. A missing name resolves to the one
// profile whose account id and role name both appear in it as whole
// tokens, e.g. a Granted-style "acme-dev.Admin.111111111111" resolves to
// hodor's "acme-dev/Admin-111111111111". Otherwise ok is false.
func MatchProfile(profiles []awsconfig.Profile) Resolver {
	return func(name string) (string, bool) {
		var match string
		for _, p := range profiles {
			if p.Name == name {
				return name, true
			}
			if hasToken(name, p.AccountID) && hasToken(name, p.RoleName) {
				if match != "" && match != p.Name {
					return "", false // ambiguous
				}
				match = p.Name
			}
		}
		return match, match != ""
	}
}

// hasToken reports whether tok occurs in s bounded by the start/end of s
// or by one of . / - _ : on both sides.
func hasToken(s, tok string) bool {
	if tok == "" {
		return false
	}
	sep := func(b byte) bool { return strings.IndexByte("./-_:", b) >= 0 }
	for i := 0; ; {
		j := strings.Index(s[i:], tok)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(tok)
		if (start == 0 || sep(s[start-1])) && (end == len(s) || sep(s[end])) {
			return true
		}
		i = start + 1
	}
}

// Paths returns the kubeconfig files to process: flag when set, else the
// existing files in $KUBECONFIG, else ~/.kube/config.
func Paths(flag string) []string {
	if flag != "" {
		return []string{flag}
	}
	if env := os.Getenv("KUBECONFIG"); env != "" {
		var out []string
		for _, p := range filepath.SplitList(env) {
			if p == "" {
				continue
			}
			if _, err := os.Stat(p); err == nil {
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	home, _ := os.UserHomeDir()
	return []string{filepath.Join(home, ".kube", "config")}
}

// isEKSGetToken reports whether exec runs `aws ... eks get-token`.
func isEKSGetToken(exec *yaml.Node) bool {
	if exec == nil || exec.Kind != yaml.MappingNode {
		return false
	}
	if filepath.Base(scalar(mapGet(exec, "command"))) != "aws" {
		return false
	}
	args := mapGet(exec, "args")
	return hasArg(args, "eks") && hasArg(args, "get-token")
}

// findEnv returns the index and value of the name/value item called name in
// an exec env list, or -1.
func findEnv(env *yaml.Node, name string) (int, string) {
	if env == nil || env.Kind != yaml.SequenceNode {
		return -1, ""
	}
	for i, item := range env.Content {
		if scalar(mapGet(item, "name")) == name {
			if v := strings.TrimSpace(scalar(mapGet(item, "value"))); v != "" {
				return i, v
			}
		}
	}
	return -1, ""
}

func hasArg(args *yaml.Node, want string) bool {
	if args == nil || args.Kind != yaml.SequenceNode {
		return false
	}
	for _, a := range args.Content {
		if v := scalar(a); v == want || strings.HasPrefix(want, "--") && strings.HasPrefix(v, want+"=") {
			return true
		}
	}
	return false
}

func argValue(args *yaml.Node, flag string) string {
	for i, a := range args.Content {
		v := scalar(a)
		if v == flag && i+1 < len(args.Content) {
			return scalar(args.Content[i+1])
		}
		if after, ok := strings.CutPrefix(v, flag+"="); ok {
			return after
		}
	}
	return ""
}

func setArgValue(args *yaml.Node, flag, value string) {
	for i, a := range args.Content {
		v := scalar(a)
		if v == flag && i+1 < len(args.Content) {
			args.Content[i+1].Value = value
			return
		}
		if strings.HasPrefix(v, flag+"=") {
			a.Value = flag + "=" + value
			return
		}
	}
}

func mapGet(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func mapDelete(m *yaml.Node, key string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return
		}
	}
}

func scalar(n *yaml.Node) string {
	if n == nil || n.Kind != yaml.ScalarNode {
		return ""
	}
	return n.Value
}

func str(v string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v}
}
