Put external tools (nuclei/xray/dirsearch/nmap/httpx...) under this folder,
one sub-directory per tool, e.g. tools/nuclei/nuclei.exe, tools/dirsearch/dirsearch.py.

Controller (packaging source, put tools HERE):
  CtlConfig/plugins/plugin-exttools/Plugin/scan/plugin-exttools/tools/<tool>/
Scan node (runtime path, written automatically when the package is pushed):
  scan-poc/plugin/plugin-exttools/tools/<tool>/
After dropping tools in place: Plugin store > My plugins > right-click this plugin >
"Install to GUI" - the controller broadcasts the whole package to every scan node.

Reference them in command templates as {tools_dir}/<tool>/<entry>.
The first path segment under tools/ is the "tool name" used for GUI authorization
(per-tool confirm popup on the scan node before first execution).

Random port binding (18-placeholder set, see the plugin GUI page "Placeholders"):
use {port} in the command template to get a FREE port allocated at task start - one per
process instance, so concurrent tasks on one node never fight over a fixed port, e.g.
  {tools_dir}/xray/xray.exe webscan --listen 127.0.0.1:{port} --html-output {output_dir}/{task_id}-xray.html
and put the SAME {port} in that tool's "Replay proxy" (e.g. http://127.0.0.1:{port}).
Result isolation across concurrent tasks comes from per-task {output_dir} + {task_id} in
file names (and {sec_proxy} if the tool must use the task's security-test proxy).

Write result files into {output_dir} (they must live inside it for collection)
and include {task_id}/{timestamp} in file names to avoid overwriting.
Configure the relative paths + render mode + rank + reported name in the plugin GUI
page ("Result collection", per tool).
