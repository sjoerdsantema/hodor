package console

import "testing"

func TestBuildDestinationShorthands(t *testing.T) {
	const r = "eu-west-1"
	cases := map[string]string{
		"":           "https://eu-west-1.console.aws.amazon.com/console/home?region=eu-west-1",
		"s3":         "https://eu-west-1.console.aws.amazon.com/s3/home?region=eu-west-1",
		"ddb":        "https://eu-west-1.console.aws.amazon.com/dynamodbv2/home?region=eu-west-1",
		"DDB":        "https://eu-west-1.console.aws.amazon.com/dynamodbv2/home?region=eu-west-1",
		"kms":        "https://eu-west-1.console.aws.amazon.com/kms/home?region=eu-west-1",
		"vpc":        "https://eu-west-1.console.aws.amazon.com/vpcconsole/home?region=eu-west-1",
		"iam":        "https://console.aws.amazon.com/iam/home?region=eu-west-1",
		"logs":       "https://eu-west-1.console.aws.amazon.com/cloudwatch/home?region=eu-west-1#logsV2:log-groups",
		"workspaces": "https://eu-west-1.console.aws.amazon.com/workspaces/home?region=eu-west-1",
	}
	for svc, want := range cases {
		got, err := BuildDestination(r, svc)
		if err != nil || got != want {
			t.Errorf("BuildDestination(%q) = %q, %v; want %q", svc, got, err, want)
		}
	}
	if _, err := BuildDestination(r, "s3/../x"); err == nil {
		t.Error("invalid service accepted")
	}
}
