# Regenerate the README demo:  vhs docs/demo.tape
# Expects `space-saver` on $PATH and $DEMO_DIR pointing at a folder that
# holds a demo-media/ made by docs/demo-media.sh. History and logs of the demo
# go to $DEMO_DIR/.space-saver, so your real history is not touched:
#
#   export DEMO_DIR=C:\demo       # short path, it shows in the header
#   sh docs/demo-media.sh "$DEMO_DIR/demo-media"
#   vhs docs/demo.tape
#
# Recorded on Windows; on macOS/Linux change the Shell to "bash" and the
# hidden setup line to:
#   cd "$DEMO_DIR" && export SPACE_SAVER_HOME="$DEMO_DIR/.space-saver" && clear
Output docs/demo.gif

Set Shell "powershell"
Set FontFamily "Cascadia Mono"
Set FontSize 15
Set Width 1300
Set Height 680
Set Padding 20
Set Theme "Catppuccin Mocha"
Set TypingSpeed 70ms

Hide
Type `cd $env:DEMO_DIR; $env:SPACE_SAVER_HOME = "$env:DEMO_DIR\.space-saver"; cls` Enter
Sleep 500ms
Show

Type "space-saver demo-media" Sleep 400ms Enter
Sleep 2.5s

# browse, biggest first
Down@300ms 3
Sleep 600ms
Up@300ms 3

# views: photos, videos, folders
Tab Sleep 1.2s
Tab Sleep 1.2s
Tab Sleep 1.5s

# open a folder, then back
Enter Sleep 1.5s
Escape Sleep 1s

# cycle presets back to Balanced
Type "p" Sleep 900ms
Type "p" Sleep 900ms
Type "p" Sleep 900ms

# CPU encoder (slower, smallest files), then compress
Type "e" Sleep 1s
Type "c" Sleep 3s
Type "y"
Sleep 16s

# back to the list: everything is marked done
Type "b" Sleep 2.5s
Type "q"
Sleep 500ms
