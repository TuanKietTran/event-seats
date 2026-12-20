# AWS deploy (single instance)

Two CloudFormation stacks run the repo's compose stack on one EC2 `t4g.small`
(Postgres in a container, 20 GB gp3, no SSH). Caddy on the instance terminates
https on ports 80 and 443 for `seats.mashallow.cloud`; port 8080 stays closed
to the outside.

- `bootstrap-role.yaml`: a role that CloudFormation assumes. It can only manage
  EC2 and security groups in one region. No access keys are created.
- `event-seats.yaml`: the security group, the instance and the Elastic IP
  association. On boot it installs Docker, clones this repo, writes a compose
  override that adds Caddy, and runs `docker compose up -d --build` with a
  generated database password. A systemd timer then checks `origin/main` every
  minute and rebuilds and recreates only what changed.

The Elastic IP is allocated by hand, outside the stack, and passed in as
`ElasticIpAllocationId` so the address survives instance replacement. CloudFormation
only associates it: it never allocates or releases it, so `aws ec2 release-address`
has to be run by hand on teardown or the address keeps being billed.

Approximate cost: 12.3 USD instance + 1.6 USD volume + 3.7 USD public IPv4 per
month.

## Deploy

```sh
export AWS_PROFILE=<profile> AWS_REGION=us-east-1
aws cloudformation deploy --stack-name event-seats-deployer \
  --template-file deploy/aws/bootstrap-role.yaml --capabilities CAPABILITY_NAMED_IAM
ROLE=$(aws cloudformation describe-stacks --stack-name event-seats-deployer \
  --query "Stacks[0].Outputs[?OutputKey=='RoleArn'].OutputValue" --output text)
aws cloudformation deploy --stack-name event-seats --role-arn "$ROLE" \
  --template-file deploy/aws/event-seats.yaml \
  --parameter-overrides VpcId=<vpc-id> SubnetId=<public-subnet-id> \
    ElasticIpAllocationId=<eipalloc-id> ElasticIpAddress=<address>
aws cloudformation describe-stacks --stack-name event-seats \
  --query "Stacks[0].Outputs[?OutputKey=='Url'].OutputValue" --output text
```

Allocate the address first, then point a plain DNS A record at it (no proxy):

```sh
aws ec2 allocate-address --domain vpc --profile event-seats \
  --tag-specifications 'ResourceType=elastic-ip,Tags=[{Key=Name,Value=event-seats}]'
```

The first boot builds the image, so allow a few minutes before the health URL
answers, and Caddy cannot get a certificate until the DNS record resolves to this
address. The address does not change when the instance is stopped and started.

## Tear down

```sh
aws cloudformation delete-stack --stack-name event-seats && aws cloudformation wait stack-delete-complete --stack-name event-seats && aws cloudformation delete-stack --stack-name event-seats-deployer
aws ec2 release-address --allocation-id <eipalloc-id> --profile event-seats
```

The last command is separate on purpose: the stack only holds the association.
