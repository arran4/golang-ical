<!-- 

Thanks for contributing!

-->

# Pull Request Template

## Description

Please include a summary of the change and which issue is fixed. Please also include relevant motivation and context. List any dependencies that are required for this change.

<!-- The following line will automatically close the issues if done correctly -->

Fixes # (issue)

## Type of change

Please delete options that are not relevant.

- [ ] Bug fix (non-breaking change which fixes an issue)
- [ ] New feature (non-breaking change which adds functionality)
- [ ] Breaking change (fix or feature that would cause existing functionality to not work as expected) -- This might take a while to be considered

## Must haves:

- [ ] Changes preserve backward compatibility with existing public APIs and defaults (or add opt-in options / `*WithOptions` helpers)
- [ ] Standards improvements distinguish normative RFC behavior from legacy compatibility defaults
- [ ] I have commented in hard-to-understand areas and anywhere the behavior is not immediately apparent
- [ ] I have made corresponding changes to documentation / comments (if any)
- [ ] `gofmt -l .`, `go test -race ./...`, and `go vet ./...` pass
- [ ] I have added tests that prove the fix is effective or that my feature works and protect against regressions

## Nice to haves:

- [ ] I have added additional function comments to new or existing functions
