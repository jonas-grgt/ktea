# The demo GIF of the transformations: a jq filter is defined on an Avro record, then records are
# browsed with the preview showing them transformed.
# Rendered by demo.sh demo-jq (make demo-jq).
Output docs/demo/demo-jq.gif

Set Shell bash
Set FontSize 16
Set LineHeight 1.2
Set Width 2560
Set Height 1440
Set Padding 24
Set Framerate 30
# Night Owl
Set Theme { "name": "Night Owl", "black": "#011627", "red": "#EF5350", "green": "#22DA6E", "yellow": "#ADDB67", "blue": "#82AAFF", "magenta": "#C792EA", "cyan": "#21C7A8", "white": "#FFFFFF", "brightBlack": "#575656", "brightRed": "#EF5350", "brightGreen": "#22DA6E", "brightYellow": "#FFEB95", "brightBlue": "#82AAFF", "brightMagenta": "#C792EA", "brightCyan": "#7FDBCA", "brightWhite": "#FFFFFF", "background": "#011627", "foreground": "#D6DEEB", "selection": "#1D3B53", "cursor": "#7E57C2" }
Set TypingSpeed 10ms

# start ktea hidden, open the records of the feedback topic and close the preview
Hide
Type "$KTEA_BIN" Enter
Wait+Screen@30s /dev\.finance\.invoice/
Type "/"
Type "customer.feedback"
Wait+Screen@10s /Total Topics:\s+1\//
Enter
Sleep 300ms
Enter
Wait+Screen@30s /Preview · Avro/
Type "p"
Wait+Screen@10s /Show Preview/

Show
Sleep 1.5s

# define the filter on a record, the result follows the typing
Enter
Wait+Screen@10s /Next Record/
Sleep 2s
Type "e"
Wait+Screen@10s /Transform records/
Sleep 1s
Backspace
Type@80ms "{stars: .rating, said: .feedback}"
Sleep 2.5s
Ctrl+S
Wait+Screen@10s /\[ transformed \]/
Sleep 2s
Escape
Sleep 1s

# open the preview and cycle through the records
Type "p"
Wait+Screen@10s /Preview · Avro · transformed/
Sleep 1.5s
Down@1s 8
Sleep 2s
