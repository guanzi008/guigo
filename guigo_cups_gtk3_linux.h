#ifndef GUIGO_CUPS_GTK3_LINUX_H
#define GUIGO_CUPS_GTK3_LINUX_H
#include <stdint.h>

int guigo3CupsLoad(void);
int guigo3CupsDests(void **destinations);
void guigo3CupsFreeDests(int count, void *destinations);
uintptr_t guigo3CupsInfo(void *destination);
void guigo3CupsFreeInfo(uintptr_t info);
char *guigo3CupsOption(char *name, int count, uintptr_t options);
int guigo3CupsSupported(void *destination, uintptr_t info, char *name, char *value);
uintptr_t guigo3CupsFind(void *destination, uintptr_t info, char *name, int supported);
int guigo3CupsCount(uintptr_t attribute);
int guigo3CupsValueTag(uintptr_t attribute);
uintptr_t guigo3CupsCollection(uintptr_t attribute, int index);
uintptr_t guigo3CupsFindAttribute(uintptr_t item, char *name, int tag);
int guigo3CupsMediaName(void *destination, uintptr_t info, char *name, unsigned flags, void *media);
int guigo3CupsInteger(uintptr_t attribute, int index);
int guigo3CupsRange(uintptr_t attribute, int index, int *upper);
char *guigo3CupsString(uintptr_t attribute, int index);
int guigo3CupsMediaCount(void *destination, uintptr_t info, unsigned flags);
int guigo3CupsMediaIndex(void *destination, uintptr_t info, int index, unsigned flags, void *media);
int guigo3CupsMediaDefault(void *destination, uintptr_t info, unsigned flags, void *media);
int guigo3CupsMediaSize(void *destination, uintptr_t info, int width, int height, unsigned flags, void *media);
#endif
