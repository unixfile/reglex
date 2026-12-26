tar xzf json-c.tar.gz
cc -O2 -Ijson-c main.c json-c/*.c
echo '{"tea": 2.5}' | ./a.out
