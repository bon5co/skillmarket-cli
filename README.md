# SkillMarket CLI

Open-source installer for skills published at [skillmarket.bon5.co](https://skillmarket.bon5.co).

```sh
curl -fsSL https://raw.githubusercontent.com/bon5co/skillmarket-cli/main/install.sh | sh
skillmarket search "browser automation"
skillmarket install author/skill
```

Windows users can download the checksummed `.exe` from GitHub Releases or run `go install github.com/bon5co/skillmarket-cli/cmd/skillmarket@latest`.

Skills install to `.agents/skills/<slug>` by default. Select a known agent or an exact location:

```sh
skillmarket install author/skill --agent codex
skillmarket install author/skill --agent claude
skillmarket install author/skill --dir ./custom-skills
```

The CLI downloads hosted files individually, verifies every checksum, and writes only safe paths beneath the destination. Curated Git skills are checked out at the immutable commit inspected by SkillMarket.

## Development

```sh
go test -race ./...
go run ./cmd/skillmarket --api http://localhost:8080 search browser
```

MIT licensed. The hosted registry is maintained separately.
