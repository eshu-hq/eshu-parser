# helm-umbrella-chart

End-to-End Integration Suite fixture. A Helm umbrella chart whose `Chart.yaml`
declares a dependency on the in-corpus `deployable-source` repository via the
subchart `repository:` URL `https://github.com/acme/deployable-source`. The
relationships engine emits `HELM_CHART_REFERENCE` evidence resolving to
`deployable-source`, materialising a `(:Repository)-[:DEPLOYS_FROM]->(:Repository)`
edge.

The End-to-End Integration Suite asserts this edge filtered on
`evidence_kinds=[HELM_CHART_REFERENCE]`, isolating the Helm chart-dependency
deployment-source verb from Kustomize and Argo CD `DEPLOYS_FROM` edges.

No proprietary data: all identifiers are synthetic (`acme` org).
