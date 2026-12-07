const fs = require("fs-extra");
const path = require("path");

exports.default = async function(context) {
  const buildDir = context.appOutDir;
  const destDir = path.join(buildDir, "GuiConfig");

  console.log("目标复制目录:", destDir);

  try {
    await fs.copy(path.join(__dirname, "../GuiConfig"), destDir, { overwrite: true });
    console.log("✅ GuiConfig 已复制到:", destDir);
  } catch (err) {
    console.error("❌ 复制 GuiConfig 失败:", err);
  }
};
