# Cross-scope CI-evidenced base-image lineage fixture.
#
# Unlike container-base-lineage, this fixture's CHILD image
# has NO Kubernetes manifest, NO content_entity reference, and NO OCI config
# source label anywhere in this repository -- its ONLY build-provenance
# evidence that container_image_identity accepts for the child is a
# ci.run/ci.artifact pair recorded by the ci_cd_run collector in its OWN,
# separate CI-run scope
# (testdata/cassettes/cicdrun/supply-chain-demo.json), naming this
# repository's canonical id as the digest's builder. Without cross-scope lookup,
# the repository-scoped container_image_identity intent this Dockerfile's `file`
# fact enqueues could never see that cross-scope CI evidence, so
# BuildProvenanceRepositoryIDs never resolved for the child and no
# DERIVED_FROM edge existed alongside the Dockerfile+OCI-label pair in the
# End-to-End Integration Suite Expected Snapshot.
#
# The builder stage's tag base is never observed as a manifest, mirroring
# container-base-lineage: a builder stage's OS packages do not ship in the
# final image and must not appear as runtime lineage.
#
# This fixture deliberately carries no application source files or Kubernetes
# manifest, so the child digest's only path to a container-image decision is
# the OCI registry manifest (identity resolution) plus the cross-scope CI
# bridge (build provenance). Its GitHub Actions workflow supplies a separate
# static image-reference fact for CI/CD run-correlation coverage; that fact
# does not replace the child digest's ci.run/ci.artifact provenance.
FROM golang:1.24 AS builder
WORKDIR /src
RUN go build -o /out/app ./...

FROM ghcr.io/acme/ci-lineage-base@sha256:c10000000000000000000000000000000000000000000000000000000010ba5e
COPY --from=builder /out/app /usr/local/bin/app
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/app"]
