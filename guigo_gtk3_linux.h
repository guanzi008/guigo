#ifndef GUIGO_GTK3_LINUX_H
#define GUIGO_GTK3_LINUX_H

int guigo3Run(const char *url, const char *script, const char *title,
             int width, int height, int min_width, int min_height,
             int content_titlebar, int maximized, int hidden, const char *colors, const char *background,
             const unsigned char *icon, int icon_length);
void guigo3Close(void);
void guigo3Activate(void);
void guigo3Hide(void);
int guigo3DialogStart(unsigned long long id, int mode, const char *title,
                      const char *default_path, const char *default_name,
                      char **filter_names, char **filter_patterns, int filter_count);
void guigo3DialogCancel(unsigned long long id);
void guigo3SetBackground(const char *color);
void guigo3SetTitle(const char *title);
void guigo3SetTitleBarColors(const char *colors);
void guigo3SetSize(int width, int height);
void guigo3SetDrag(double x, double y, double width, double height);
int guigo3Print(unsigned long long id, int dialog, const char *settings, const char *values,
                double width, double height, int landscape, int has_margins,
                double top, double right, double bottom, double left);
#endif
