# Publishing

1. Run `make test` and `make vet`.
2. Update `CHANGELOG.md`.
3. Commit the release changes.
4. Create and push a version tag, for example `git tag v0.1.0 && git push origin v0.1.0`.
5. GitHub Actions builds Linux amd64 and arm64 binaries and publishes `SHA256SUMS`.
6. Verify the release assets and perform a clean installation test.
