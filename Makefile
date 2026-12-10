# ABOUTME: Build, check and install targets for cms.
# ABOUTME: The version comes from the git tag via Go's build info, so no ldflags here.

PREFIX ?= /usr/local

.PHONY: build check localinstall globalinstall

build:
	go build -o cms .

check:
	scripts/check

localinstall: check
	go build -o $(HOME)/bin/cms .
	$(HOME)/bin/cms --version

globalinstall: check
	go build -o cms .
	install -d $(PREFIX)/bin $(PREFIX)/share/man/man1
	install -m 0755 cms $(PREFIX)/bin/cms
	install -m 0644 cms.1 $(PREFIX)/share/man/man1/cms.1
	$(PREFIX)/bin/cms --version
