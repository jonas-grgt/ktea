# The demo GIF of the README, a short tour: topics, records with preview, a record,
# the lag of a consumer group and a schema. Rendered by demo.sh (make demo).
Output docs/demo/demo.gif

Set Shell bash
Set FontSize 15
Set LineHeight 1.25
Set Width 1792
Set Height 1025
Set Padding 16
# Night Owl
Set Theme { "name": "Night Owl", "black": "#011627", "red": "#EF5350", "green": "#22DA6E", "yellow": "#ADDB67", "blue": "#82AAFF", "magenta": "#C792EA", "cyan": "#21C7A8", "white": "#FFFFFF", "brightBlack": "#575656", "brightRed": "#EF5350", "brightGreen": "#22DA6E", "brightYellow": "#FFEB95", "brightBlue": "#82AAFF", "brightMagenta": "#C792EA", "brightCyan": "#7FDBCA", "brightWhite": "#FFFFFF", "background": "#011627", "foreground": "#D6DEEB", "selection": "#1D3B53", "cursor": "#7E57C2" }
Set TypingSpeed 10ms

# start ktea hidden, the title shows before the topics are loaded, wait for one of them
Hide
Type "$KTEA_BIN" Enter
Wait+Screen@30s /dev\.finance\.invoice/

Show
Sleep 1.5s

# the records of a topic, the preview follows the selection
Type@80ms "/"
Sleep 300ms
Type@80ms "payment"
Sleep 600ms
Enter
Sleep 600ms
Enter
# keys are taken once all records are read: the default limit of 500, at times
# one more is read (fixed by kfee 053ca2e, not ported yet)
Wait+Screen@30s /Records:\s+50[01]/
Sleep 1s
Down@400ms 3
Sleep 1.5s

# the selected record with its headers
Enter
Sleep 2.5s
Escape
Sleep 800ms
Escape
Sleep 800ms

# the lag of a consumer group
Ctrl+L
Wait+Screen@20s /generator/
Sleep 800ms
Type@80ms "/"
Sleep 300ms
Type@80ms "generator"
Sleep 600ms
Enter
Sleep 500ms
Enter
Wait+Screen@20s /Total Lag/
Sleep 2.5s
Escape
Sleep 800ms

# a schema in the schema registry
Ctrl+L
Wait+Screen@20s /PaymentProcessed/
Sleep 800ms
Type@80ms "/"
Sleep 300ms
Type@80ms "PaymentProcessed"
Sleep 600ms
Enter
Sleep 500ms
Enter
Wait+Screen@20s /"namespace"/
Sleep 3s
