run/debug main.go in goland with argument `-debug`

it prints out a long line that looks like `TF_REATTACH_PROVIDERS='...'`

copy that line and paste it in a shell followed by the terraform command:
```
$ TF_REATTACH_PROVIDERS='...' tofu apply
```
