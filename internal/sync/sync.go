// Package sync discovers the accounts and roles available through an AWS
// IAM Identity Center (SSO) portal and writes matching profiles into a
// managed block of the AWS config file.
package sync

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sso"
	"github.com/sjoerdsantema/hodor/internal/awsconfig"
	"github.com/sjoerdsantema/hodor/internal/safewrite"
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
// <path>.hodor-backup-<timestamp> and atomically replaces it with data. It
// returns the backup path ("" when the file did not exist).
func WriteConfig(path string, data []byte) (string, error) {
	return safewrite.ReplaceWithBackup(path, data)
}
