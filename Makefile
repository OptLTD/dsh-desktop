.PHONY: wails macos macos-app windows windows-amd64 windows-arm64 windows-exe test tidy

DESKTOP_LDFLAGS := CGO_CFLAGS="-mmacosx-version-min=11.0" CGO_LDFLAGS="-mmacosx-version-min=11.0"

APP_NAME := DSH
APP_VERSION := 0.1.0
VERSION_PKG := github.com/OptLTD/dsh-desktop/internal/version
VERSION_LDFLAGS := -X $(VERSION_PKG).Version=$(APP_VERSION)

wails:
	$(DESKTOP_LDFLAGS) go run ./cmd/desktop

test:
	go test ./internal/...

tidy:
	go mod tidy

macos:
	$(DESKTOP_LDFLAGS) go build -trimpath -ldflags="$(VERSION_LDFLAGS) -s -w" \
		-o dsh-desktop ./cmd/desktop
	@$(MAKE) macos-app

macos-app:
	mkdir -p bin/$(APP_NAME).app/Contents/MacOS bin/$(APP_NAME).app/Contents/Resources
	cp build/darwin/Info.plist "bin/$(APP_NAME).app/Contents/"
	cp build/darwin/icons.icns "bin/$(APP_NAME).app/Contents/Resources/"
	cp dsh-desktop "bin/$(APP_NAME).app/Contents/MacOS/$(APP_NAME)"
	rm -rf "bin/$(APP_NAME).app/Contents/Resources/dsh"
	/usr/libexec/PlistBuddy -c "Set :CFBundleShortVersionString $(APP_VERSION)" "bin/$(APP_NAME).app/Contents/Info.plist"
	/usr/libexec/PlistBuddy -c "Set :CFBundleVersion $(APP_VERSION)" "bin/$(APP_NAME).app/Contents/Info.plist"
	codesign --force --deep --sign - "bin/$(APP_NAME).app"
	@echo "App: bin/$(APP_NAME).app"

WAILS3 := env CI=true TERM=dumb NO_COLOR=1 wails3

windows:
	@command -v wails3 >/dev/null 2>&1 || { echo "error: wails3 not found (go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-beta.3)"; exit 1; }
	@command -v makensis >/dev/null 2>&1 || { echo "error: makensis not found (brew install makensis / choco install nsis)"; exit 1; }
	mkdir -p bin
	$(MAKE) -j2 windows-amd64 windows-arm64
	$(WAILS3) generate webview2bootstrapper -dir build/windows/nsis </dev/null
	cp bin/$(APP_NAME)-amd64.exe build/windows/nsis/$(APP_NAME)-amd64.exe
	cp bin/$(APP_NAME)-arm64.exe build/windows/nsis/$(APP_NAME)-arm64.exe
	cd build/windows/nsis && makensis \
		-DINFO_PRODUCTVERSION=$(APP_VERSION) \
		-DARG_WAILS_AMD64_BINARY=$(APP_NAME)-amd64.exe \
		-DARG_WAILS_ARM64_BINARY=$(APP_NAME)-arm64.exe \
		project.nsi || echo "warning: makensis failed; portable exes are in bin/ (Homebrew makensis 3.11 on macOS ARM may crash)"
	rm -f build/windows/nsis/$(APP_NAME)-amd64.exe build/windows/nsis/$(APP_NAME)-arm64.exe
	@test -f bin/$(APP_NAME)-amd64.exe && test -f bin/$(APP_NAME)-arm64.exe
	@if [ -f bin/$(APP_NAME)-installer.exe ]; then echo "Installer: bin/$(APP_NAME)-installer.exe"; \
	else echo "Portable: bin/$(APP_NAME)-amd64.exe bin/$(APP_NAME)-arm64.exe"; fi

windows-amd64:
	$(MAKE) windows-exe ARCH=amd64

windows-arm64:
	$(MAKE) windows-exe ARCH=arm64

windows-exe:
	@test -n "$(ARCH)" || { echo "error: ARCH=amd64|arm64 required"; exit 1; }
	$(WAILS3) generate syso -arch $(ARCH) \
		-icon build/windows/icon.ico \
		-manifest build/windows/wails.exe.manifest \
		-info build/windows/info.json \
		-out cmd/desktop/wails_windows_$(ARCH).syso </dev/null
	GOOS=windows GOARCH=$(ARCH) CGO_ENABLED=0 \
		go build -trimpath -ldflags="-H windowsgui -s -w $(VERSION_LDFLAGS)" \
		-o bin/$(APP_NAME)-$(ARCH).exe ./cmd/desktop
	rm -f cmd/desktop/wails_windows_$(ARCH).syso
	@test -f bin/$(APP_NAME)-$(ARCH).exe || { echo "error: missing bin/$(APP_NAME)-$(ARCH).exe"; exit 1; }
	@echo "Built bin/$(APP_NAME)-$(ARCH).exe"
