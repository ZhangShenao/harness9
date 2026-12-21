# docs/assets/harness9-demo.tape
# Regenerate: vhs docs/assets/harness9-demo.tape   (run from the repository root)
Output docs/assets/harness9-demo.gif

Require go

Set Shell "bash"
Set FontFamily "JetBrains Mono"
Set FontSize 18
Set Width 1000
Set Height 560
Set Padding 20
Set Framerate 20
Set TypingSpeed 45ms
Set Theme "Catppuccin Mocha"
Set WindowBar "Colorful"
Set WindowBarSize 32
Set WaitTimeout 30s

Env GOTOOLCHAIN "auto"

# Pre-build so the first run does not show compile time (hidden from the recording)
Hide
Type "go build -o /tmp/harness9-tool-failure ./examples/tool-failure && go build -o /tmp/harness9-concurrent-sessions ./examples/concurrent-sessions && echo BUILD_OK" Enter
Wait+Screen /BUILD_OK/
Type "export PS1='$ '" Enter
Wait+Screen /BUILD_OK/
Type "clear" Enter
Sleep 300ms
Show
Sleep 800ms

Type "# harness9: explicit, embeddable Agent loop for Go" Enter
Sleep 1.5s

Type "go run ./examples/tool-failure" Enter
Wait+Screen /run.completed turns=3/
Sleep 2s

Type "# tool error -> tool.completed observation (is_error=true) -> model retries -> run.completed" Enter
Sleep 2.5s

Type "go run ./examples/concurrent-sessions" Enter
Wait+Screen /concurrent: overlapped/
Sleep 2s

Type "# one Agent, overlapping sessions, separate history and run ids" Enter
Sleep 2s

Type "# no API key needed - github.com/ZhangShenao/harness9" Enter
Sleep 2.5s
