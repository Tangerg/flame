export const businessMessages = {
  scenes: { "zh-CN": "产品场景", en: "Product scenes" },
  stories: {
    attachments: {
      title: { "zh-CN": "输入区附件", en: "ComposerAttachments" },
      summary: {
        "zh-CN": "图片读取中、读取失败和引用文件时的输入区。移除后回到同一个输入框。",
        en: "Images being read, images that failed and file references. Removing one returns to the same input.",
      },
    },
    references: {
      title: { "zh-CN": "引用来源", en: "MarkdownReferences" },
      summary: {
        "zh-CN": "从正文跳到来源说明，再回到刚才读的那一处。",
        en: "Go from the text to its source and back to the same place.",
      },
    },
    agent: {
      title: { "zh-CN": "会话", en: "Sessions" },
      summary: {
        "zh-CN": "会话在运行、等待、出错、停止和回看时的样子。",
        en: "A session as it runs, waits, fails, stops and is read again.",
      },
    },
    workspace: {
      title: { "zh-CN": "右侧面板", en: "Right panel" },
      summary: {
        "zh-CN": "文件改动、技能、记忆和其他插件在右侧面板里的样子。",
        en: "File changes, skills, memory and other plugins in the right panel.",
      },
    },
    settings: {
      title: { "zh-CN": "设置", en: "Settings" },
      summary: { "zh-CN": "设置里的每一页。", en: "Every page of the settings." },
    },
    shell: {
      title: { "zh-CN": "侧栏", en: "Sidebar" },
      summary: {
        "zh-CN": "有会话、没有会话、加载中和加载失败时的侧栏。",
        en: "The sidebar with sessions, without any, while loading and after a failure.",
      },
    },
    computer: {
      title: { "zh-CN": "计算机控制台", en: "Computer console" },
      summary: {
        "zh-CN": "查看并接管正在操作的桌面。",
        en: "Watch a desktop being used, and take over.",
      },
    },
    composition: {
      title: { "zh-CN": "插件外框", en: "Plugin frames" },
      summary: {
        "zh-CN": "插件给界面加上一层或多层外框。",
        en: "One or more frames that plugins add around the interface.",
      },
    },
  },
  variants: {
    long: { "zh-CN": "长内容", en: "Long content" },
    short: { "zh-CN": "短内容", en: "Short content" },
    failure: { "zh-CN": "失败", en: "Failure" },
    pending: { "zh-CN": "读取中", en: "Reading" },
    reference: { "zh-CN": "文件引用", en: "File reference" },
    mixed: { "zh-CN": "两张图与引用", en: "Two images and a reference" },
  },
  samples: {
    referenceAnswer: {
      "zh-CN":
        '# 带来源的结论\n\n已确认的观察支持当前结论。[^来源] 阅读[来源说明](https://example.test/contract "查看来源说明")可以了解上下文。\n\n继续比较材料时，再次引用同一份来源。[^来源] 返回后仍应停留在选中的这处引用。',
      en: '# A supported answer\n\nThe accepted observation supports the current conclusion.[^来源] The [source guide](https://example.test/contract "Read the source guide") supplies its context.\n\nCompare the same supporting material again.[^来源] Returning should keep this chosen reference in view.',
    },
    referenceShort: {
      "zh-CN": "保留原始观察及其对应的上下文。",
      en: "Keep the original observation with the context that supports it.",
    },
    referenceLong: {
      "zh-CN": [
        "来源说明保留已经观察到的材料，并说明它与当前结论之间的关系。读者可以先检查这份说明，再决定是否继续查看原始记录。这里的文字属于支持材料，使用较轻的视觉层级，但仍然需要保持清楚可读。引用的对象不会因为展开来源、调整窗口或改变字号而发生变化。",
        "比较多份材料时，需要区分原始记录和读者对记录的解释。同一段说明可以被正文中的不同位置引用，每个返回入口都应该回到对应的引用位置。来源内容较长时，读者可以在当前文档里继续阅读，不必关闭整个任务或重新寻找刚才的结论。",
        "完成比较后，返回原文并继续当前工作。保留已经确认的观察，明确仍然未知的部分，并让来源与结论之间的联系保持可见。返回入口应当直接可辨识，而不依赖悬停之后才出现的提示。较窄的窗口和较大的字号仍需保留完整的来源内容和各自的返回路径。",
      ].join("\n\n"),
      en: [
        "The source note retains the observed material and explains how it supports the current conclusion. Read this context before deciding whether to inspect the original record. Supporting text keeps a quieter hierarchy while remaining readable. Opening a source, resizing the window or changing the text size must not change the object being referenced. The note belongs to this answer and keeps its original identity throughout the reading task.",
        "When comparing several materials, distinguish the captured record from an interpretation of that record. Different parts of an answer can refer to the same source, and each return link must lead to its corresponding reference. A longer note remains readable within the current document. The reader should not need to close the task or search for the conclusion again merely because the supporting context takes more than one screen to read.",
        "After comparing the material, return to the answer and continue the current work. Retain confirmed observations, identify what remains unknown and keep the relationship between source and conclusion clear. Return links should be recognizable before hovering over them. Narrow windows and larger text must retain the full note and each distinct return path. The reader can then use the same source to check another part of the answer without starting the task over.",
      ].join("\n\n"),
    },
    attachmentDraft: {
      "zh-CN": "检查附件后继续编辑这份草稿。",
      en: "Keep this draft while reviewing attachments.",
    },
  },
} as const;
