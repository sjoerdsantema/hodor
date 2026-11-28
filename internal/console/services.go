package console

import (
	"sort"
	"strings"
)

// Service is a console destination: the URL path under the console host,
// an optional #fragment (a sub-page of a console app), and whether the
// console is global (served from console.aws.amazon.com, no region host).
type Service struct {
	Name     string // display name, e.g. "DynamoDB"
	Path     string // e.g. "dynamodbv2/home"
	Fragment string // e.g. "LoadBalancers:" (without the #)
	Global   bool
}

// services maps a shorthand to its console destination. Several shorthands
// may point to the same destination; ServiceNames lists them all.
var services = map[string]Service{
	"console": {Name: "console home", Path: "console/home"},

	// Compute
	"ec2":    {Name: "EC2", Path: "ec2/home"},
	"asg":    {Name: "EC2 Auto Scaling groups", Path: "ec2/home", Fragment: "AutoScalingGroups:"},
	"elb":    {Name: "EC2 load balancers", Path: "ec2/home", Fragment: "LoadBalancers:"},
	"alb":    {Name: "EC2 load balancers", Path: "ec2/home", Fragment: "LoadBalancers:"},
	"sg":     {Name: "EC2 security groups", Path: "ec2/home", Fragment: "SecurityGroups:"},
	"lambda": {Name: "Lambda", Path: "lambda/home"},
	"ecs":    {Name: "ECS", Path: "ecs/v2/home"},
	"ecr":    {Name: "ECR", Path: "ecr/home"},
	"eks":    {Name: "EKS", Path: "eks/home"},

	// Storage and databases
	"s3":          {Name: "S3", Path: "s3/home"},
	"efs":         {Name: "EFS", Path: "efs/home"},
	"backup":      {Name: "AWS Backup", Path: "backup/home"},
	"ddb":         {Name: "DynamoDB", Path: "dynamodbv2/home"},
	"dynamodb":    {Name: "DynamoDB", Path: "dynamodbv2/home"},
	"rds":         {Name: "RDS", Path: "rds/home"},
	"elasticache": {Name: "ElastiCache", Path: "elasticache/home"},
	"redshift":    {Name: "Redshift", Path: "redshiftv2/home"},
	"opensearch":  {Name: "OpenSearch", Path: "aos/home"},

	// Networking
	"vpc":        {Name: "VPC", Path: "vpcconsole/home"},
	"tgw":        {Name: "VPC transit gateways", Path: "vpcconsole/home", Fragment: "TransitGateways:"},
	"r53":        {Name: "Route 53", Path: "route53/v2/home", Global: true},
	"route53":    {Name: "Route 53", Path: "route53/v2/home", Global: true},
	"cf":         {Name: "CloudFront", Path: "cloudfront/v4/home", Global: true},
	"cloudfront": {Name: "CloudFront", Path: "cloudfront/v4/home", Global: true},
	"apigw":      {Name: "API Gateway", Path: "apigateway/main"},
	"acm":        {Name: "Certificate Manager", Path: "acm/home"},
	"waf":        {Name: "WAF", Path: "wafv2/homev2"},
	"ram":        {Name: "Resource Access Manager", Path: "ram/home"},

	// Security and identity
	"iam":         {Name: "IAM", Path: "iam/home", Global: true},
	"sso":         {Name: "IAM Identity Center", Path: "singlesignon/home"},
	"kms":         {Name: "KMS", Path: "kms/home"},
	"secrets":     {Name: "Secrets Manager", Path: "secretsmanager/home"},
	"gd":          {Name: "GuardDuty", Path: "guardduty/home"},
	"guardduty":   {Name: "GuardDuty", Path: "guardduty/home"},
	"sh":          {Name: "Security Hub", Path: "securityhub/home"},
	"securityhub": {Name: "Security Hub", Path: "securityhub/home"},
	"cognito":     {Name: "Cognito", Path: "cognito/home"},

	// Management and monitoring
	"cw":         {Name: "CloudWatch", Path: "cloudwatch/home"},
	"cloudwatch": {Name: "CloudWatch", Path: "cloudwatch/home"},
	"logs":       {Name: "CloudWatch Logs", Path: "cloudwatch/home", Fragment: "logsV2:log-groups"},
	"cfn":        {Name: "CloudFormation", Path: "cloudformation/home"},
	"ct":         {Name: "CloudTrail", Path: "cloudtrailv2/home"},
	"cloudtrail": {Name: "CloudTrail", Path: "cloudtrailv2/home"},
	"config":     {Name: "AWS Config", Path: "config/home"},
	"ssm":        {Name: "Systems Manager", Path: "systems-manager/home"},
	"org":        {Name: "Organizations", Path: "organizations/v2/home", Global: true},
	"billing":    {Name: "Billing", Path: "billing/home", Global: true},
	"ce":         {Name: "Cost Explorer", Path: "costmanagement/home", Global: true},

	// Integration and analytics
	"sqs":          {Name: "SQS", Path: "sqs/v3/home"},
	"sns":          {Name: "SNS", Path: "sns/v3/home"},
	"sfn":          {Name: "Step Functions", Path: "states/home"},
	"events":       {Name: "EventBridge", Path: "events/home"},
	"kinesis":      {Name: "Kinesis", Path: "kinesis/home"},
	"msk":          {Name: "MSK", Path: "msk/home"},
	"glue":         {Name: "Glue", Path: "glue/home"},
	"athena":       {Name: "Athena", Path: "athena/home"},
	"ses":          {Name: "SES", Path: "ses/home"},
	"bedrock":      {Name: "Bedrock", Path: "bedrock/home"},
	"sagemaker":    {Name: "SageMaker", Path: "sagemaker/home"},
	"codebuild":    {Name: "CodeBuild", Path: "codesuite/codebuild/home"},
	"codepipeline": {Name: "CodePipeline", Path: "codesuite/codepipeline/home"},
}

// ResolveService turns a --service value into a console destination. Known
// shorthands (case-insensitive) map to their console app; any other valid
// name is used as the console path as-is ("<name>/home"), so consoles hodor
// does not know yet still work. An empty value is the console home. ok is
// false when name is not a valid console path name.
func ResolveService(name string) (s Service, ok bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		name = DefaultService
	}
	if s, ok := services[name]; ok {
		return s, true
	}
	if !serviceRe.MatchString(name) {
		return Service{}, false
	}
	return Service{Name: name, Path: name + "/home"}, true
}

// ServiceNames returns all known shorthands, sorted.
func ServiceNames() []string {
	names := make([]string, 0, len(services))
	for n := range services {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Lookup returns the destination of a known shorthand.
func Lookup(name string) (Service, bool) {
	s, ok := services[strings.ToLower(name)]
	return s, ok
}
