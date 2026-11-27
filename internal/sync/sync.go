// Package sync discovers the accounts and roles available through an AWS
// IAM Identity Center (SSO) portal and writes matching profiles into a
// managed block of the AWS config file.
package sync

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sso"
	"github.com/sjoerdsantema/lieuwe/internal/awsconfig"
)

// Role is an account/role pair the SSO user can access.
type Role struct {
	AccountID   string
	AccountName string
	RoleName    string
}

// FetchRoles lists every account and role visible with the SSO access token,
// following pagination. Results are sorted by account name, then role.
func FetchRoles(ctx context.Context, ssoRegion, accessToken string) ([]Role, error) {
	client := sso.New(sso.Options{Region: ssoRegion})

	var roles []Role
	accounts := sso.NewListAccountsPaginator(client, &sso.ListAccountsInput{AccessToken: aws.String(accessToken)})
	for accounts.HasMorePages() {
		page, err := accounts.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("listing SSO accounts: %w", err)
		}
		for _, acct := range page.AccountList {
			accountID := aws.ToString(acct.AccountId)
			rp := sso.NewListAccountRolesPaginator(client, &sso.ListAccountRolesInput{
				AccessToken: aws.String(accessToken),
				AccountId:   aws.String(accountID),
			})
			for rp.HasMorePages() {
				rpage, err := rp.NextPage(ctx)
				if err != nil {
					return nil, fmt.Errorf("listing SSO roles for account %s: %w", accountID, err)
				}
				for _, r := range rpage.RoleList {
					roles = append(roles, Role{
						AccountID:   accountID,
						AccountName: aws.ToString(acct.AccountName),
						RoleName:    aws.ToString(r.RoleName),
					})
				}
			}
		}
	}
	sort.Slice(roles, func(i, j int) bool {
		if roles[i].AccountName != roles[j].AccountName {
			return roles[i].AccountName < roles[j].AccountName
		}
		if roles[i].AccountID != roles[j].AccountID {
			return roles[i].AccountID < roles[j].AccountID
		}
		return roles[i].RoleName < roles[j].RoleName
	})
	return roles, nil
}

// DesiredProfiles turns roles into managed profiles named
// <accountName>/<roleName>-<accountId> that reference the sso-session.
func DesiredProfiles(roles []Role, sess awsconfig.Session, region string) []Profile {
	out := make([]Profile, 0, len(roles))
	for _, r := range roles {
		acct := r.AccountName
		if acct == "" {
			acct = r.AccountID
		}
		out = append(out, Profile{
			Name:        sanitize(acct) + "/" + sanitize(r.RoleName) + "-" + r.AccountID,
			SessionName: sess.Name,
			StartURL:    sess.StartURL,
			AccountID:   r.AccountID,
			RoleName:    r.RoleName,
			Region:      region,
		})
	}
	return out
}

// sanitize makes a name safe inside an INI section header.
func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ' || r == '\t' || r == '[' || r == ']' || r == '#' || r == ';' || r == '=':
			return '-'
		case r < 0x20:
			return -1
		}
		return r
	}, strings.TrimSpace(s))
}

// WriteConfig backs up the AWS config file at path to
// <path>.lieuwe-backup-<timestamp> and atomically replaces it with data
// (temp file in the same directory + rename, mode 0600). Symlinks are
// followed so a symlinked config keeps pointing at the updated file. It
// returns the backup path ("" when the file did not exist).
func WriteConfig(path string, data []byte) (string, error) {
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved
	}

	var backup string
	if orig, err := os.ReadFile(target); err == nil {
		backup = fmt.Sprintf("%s.lieuwe-backup-%s", path, time.Now().Format("20060102T150405"))
		if err := os.WriteFile(backup, orig, 0o600); err != nil {
			return "", fmt.Errorf("writing backup %s: %w", backup, err)
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("reading AWS config file: %w", err)
	}

	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return backup, err
	}
	tmp, err := os.CreateTemp(dir, ".lieuwe-config-*")
	if err != nil {
		return backup, fmt.Errorf("creating temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return backup, err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return backup, fmt.Errorf("writing temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return backup, err
	}
	if err := tmp.Close(); err != nil {
		return backup, err
	}
	if err := os.Rename(tmpName, target); err != nil {
		return backup, fmt.Errorf("replacing %s: %w", target, err)
	}
	return backup, nil
}
