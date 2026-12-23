- `wwctl overlay import` gives the imported file the mode of its source,
  including the setuid, setgid and sticky bits, instead of applying the umask
  to a new file (`0777` became `0755`) or keeping the mode of an overwritten
  one. #1417
