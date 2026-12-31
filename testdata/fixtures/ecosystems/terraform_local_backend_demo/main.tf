terraform {
  required_version = ">= 1.5.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
  }

  # Deliberately bare: no explicit `path` attribute. Terraform's own
  # documented default applies -- "terraform.tfstate" relative to the root
  # module directory (https://developer.hashicorp.com/terraform/language/backend/local)
  # -- and issue #5594's fix (go/internal/tfstate/backend_config_local.go)
  # applies that same default when resolving config-vs-state drift ownership
  # for a `backend "local" {}` block that omits `path`. This file sits at
  # this repo's ROOT, so the resolved locator is exactly
  # filepath.Join(<this repo's checkout root>, "terraform.tfstate") -- no
  # module-relative directory component.
  #
  # This fixture provides End-to-End Integration Suite coverage for a
  # `backend "local" {}` block alongside terraform_comprehensive's
  # `backend "s3" {}` fixture (aligned with
  # testdata/cassettes/terraformstate/supply-chain-demo.json).
  # Without it, the default-path resolution for local backends would have no
  # live integration coverage. The state side of this fixture's
  # backend lives in the SAME cassette file, under a scope whose scope_id is
  # the $LOCAL_BACKEND_SCOPE_ID$ sentinel: a BackendLocal locator is an
  # absolute path rooted at this repo's real, run-time git-checkout location
  # (the integration runner stages every fixture inside a fresh
  # `mktemp -d` per run), so neither the cassette nor this snapshot can pin
  # the resolved scope_id as a literal. The integration runner
  # resolves it after bootstrap-index commits this repo's `repository` fact,
  # via the local-backend scope-id helper, and substitutes it
  # into both the cassette and the snapshot's query shapes before the query
  # phase runs.
  #
  # None of this fixture's resource addresses overlap the cassette's
  # terraform_local_backend_demo state resources by design, so every resource
  # on both sides drifts (added_in_config / added_in_state), proving a real,
  # non-vacuous "exact" outcome finding materializes for this scope --
  # distinct from terraform_comprehensive's S3-backed scope, and distinct
  # from the deliberately-unresolvable orphaned-backend scope in the same
  # cassette that proves the "unresolved" outcome instead.
  backend "local" {}
}

provider "aws" {
  region = "us-east-1"
}

resource "aws_instance" "local_backend_demo" {
  ami           = "ami-0localbackend000001"
  instance_type = "t3.micro"

  tags = {
    Name = "local-backend-demo"
  }
}

resource "aws_s3_bucket" "local_backend_demo" {
  bucket = "local-backend-demo-bucket"

  tags = {
    Name = "local-backend-demo-bucket"
  }
}
