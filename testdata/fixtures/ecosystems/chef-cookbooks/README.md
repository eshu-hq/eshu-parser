# chef-cookbooks

End-to-End Integration Suite fixture. A Berkshelf `Berksfile` whose `acme-base`
cookbook is sourced from the `deployable-source` repository, declared with an
explicit git source:

```ruby
cookbook 'acme-base',
  git: 'https://github.com/acme/deployable-source',
  branch: 'main'
```

This produces a `CHEF_COOKBOOK_DEPENDENCY` evidence fact that resolves to the
in-corpus `deployable-source` repository, materialising a
`(:Repository)-[:DEPENDS_ON]->(:Repository)` edge. The End-to-End Integration
Suite asserts it as an evidence-filtered required correlation so the Chef
cookbook-dependency verb is isolated from package-consumption, Ansible role,
and Puppet module `DEPENDS_ON` edges (see the Expected Snapshot's
`evidence_kinds` predicate).

Supermarket-only `cookbook` entries (no `git:` source) are intentionally inert:
the emitter resolves only cookbooks that name an explicit git URL, so it never
fabricates a repository edge for a Chef Supermarket version constraint.

No proprietary data: all identifiers are synthetic (`acme` org, generic
`acme-base` cookbook).
