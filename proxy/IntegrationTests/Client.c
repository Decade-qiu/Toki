// A single challenge and reply against the local test origin. No system proxy settings.
#include <arpa/inet.h>
#include <stdio.h>
#include <stdlib.h>
#include <unistd.h>
#include <string.h>

int main(int argc, char **argv) {
    if (argc != 4) return 1;
    alarm(6);
    int fd = socket(AF_INET, SOCK_STREAM, 0);
    struct sockaddr_in dst = { .sin_family = AF_INET, .sin_port = htons(atoi(argv[2])) };
    if (inet_pton(AF_INET, argv[1], &dst.sin_addr) != 1 ||
        connect(fd, (struct sockaddr *)&dst, sizeof(dst))) return 2;
    FILE *s = fdopen(fd, "r+");
    if (!s) return 3;
    fprintf(s, "%s\n", argv[3]);
    fflush(s);
    char reply[256];
    if (!fgets(reply, sizeof(reply), s)) return 4;
    fputs(reply, stdout);
    fclose(s);
}
