import { foundationGroups as groups } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { ComponentStory } from "./story";

const components: readonly Omit<ComponentStory, "kind">[] = [
  {
    id: "button",
    title: { en: "Button", "zh-CN": "按钮" },
    summary: {
      en: "Performs an action. Orange is kept for the one that matters most.",
      "zh-CN": "执行一个操作。橙色留给最重要的那一个。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/button.tsx",
    fit: "content",
    variants: [views.styles, views.sizes, views.states, views.inks, views.shapes, views.marks],
    load: () =>
      import("./foundationControls").then((module) => ({ default: module.ButtonExample })),
  },
  {
    id: "split-button",
    title: { en: "SplitButton", "zh-CN": "组合按钮" },
    summary: {
      en: "Run the usual command directly and find its variations in the menu beside it.",
      "zh-CN": "直接执行最常用的操作，其余做法在旁边的菜单里。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/split-button.tsx",
    fit: "content",
    variants: [
      views.editable,
      views.pending,
      { id: "menu-pending", title: { en: "Menu action pending", "zh-CN": "菜单操作进行中" } },
      views.disabled,
    ],
    load: () =>
      import("./foundationControls").then((module) => ({ default: module.SplitButtonExample })),
  },
  {
    id: "icon-only-button",
    title: { en: "IconButton", "zh-CN": "图标按钮" },
    summary: {
      en: "An icon in place of words, with an unread count when it needs one.",
      "zh-CN": "用图标代替文字，角上可以带未读数。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/button.tsx",
    fit: "content",
    variants: [views.sizes, views.states],
    load: () =>
      import("./foundationControls").then((module) => ({ default: module.IconOnlyButtonExample })),
  },
  {
    id: "shortcut-keys",
    title: { en: "ShortcutKeys", "zh-CN": "组合键" },
    summary: {
      en: "Shortcuts the way this system writes them, as keycaps or in short at the end of a row.",
      "zh-CN": "按当前系统的习惯写出快捷键，可以是键帽，也可以是行尾的简写。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/shortcut-keys.tsx",
    fit: "column",
    variants: [views.styles, views.compact],
    load: () =>
      import("./foundationShortcuts").then((module) => ({ default: module.ShortcutKeysExample })),
  },
  {
    id: "input",
    title: { en: "Input", "zh-CN": "单行输入" },
    summary: {
      en: "A line of text that says what is wrong right where it is.",
      "zh-CN": "输入一行文字，哪里不对就在哪里说明。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/text-field.tsx",
    fit: "column",
    variants: [views.styles, views.states],
    load: () => import("./foundationControls").then((module) => ({ default: module.InputExample })),
  },
  {
    id: "text-area",
    title: { en: "TextArea", "zh-CN": "多行输入" },
    summary: {
      en: "Several lines of text in a field that grows with them.",
      "zh-CN": "输入几行文字，高度随内容增长。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/text-field.tsx",
    fit: "column",
    variants: [views.styles, views.autosize, views.states],
    load: () =>
      import("./foundationControls").then((module) => ({ default: module.TextAreaExample })),
  },
  {
    id: "commit-field",
    title: { en: "CommitField", "zh-CN": "完成编辑后写入" },
    summary: {
      en: "Press Enter or leave the field to apply a change. Escape restores the last accepted value.",
      "zh-CN": "回车或移出焦点后写入，按 Escape 恢复上一次确认的值。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/commit-field.tsx",
    fit: "column",
    variants: [views.singleLine, views.multiline, views.numeric, views.readOnly],
    load: () =>
      import("./foundationControls").then((module) => ({ default: module.CommitFieldExample })),
  },
  {
    id: "search-field",
    title: { en: "SearchField", "zh-CN": "搜索框" },
    summary: {
      en: "Filters as you type. Escape clears it.",
      "zh-CN": "边输入边筛选，按 Escape 清空。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/search-field.tsx",
    fit: "column",
    variants: [views.editable, views.disabled],
    load: () =>
      import("./foundationControls").then((module) => ({ default: module.SearchExample })),
  },
  {
    id: "checkbox",
    title: { en: "Checkbox", "zh-CN": "复选框" },
    summary: {
      en: "Ticks one thing.",
      "zh-CN": "勾选一项。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/checkbox.tsx",
    fit: "content",
    variants: [views.editable, views.disabled],
    load: () =>
      import("./foundationControls").then((module) => ({ default: module.CheckboxExample })),
  },
  {
    id: "switch",
    title: { en: "Switch", "zh-CN": "开关" },
    summary: {
      en: "Turns something on or off at once.",
      "zh-CN": "打开或关闭一项，立即生效。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/switch.tsx",
    fit: "content",
    variants: [views.editable, views.disabled, views.pending],
    load: () =>
      import("./foundationControls").then((module) => ({ default: module.SwitchExample })),
  },
  {
    id: "select",
    title: { en: "Select", "zh-CN": "选择框" },
    summary: {
      en: "Picks one of a list, with a search when the list is long.",
      "zh-CN": "从一列选项中选一个，选项多时可以搜索。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/select.tsx",
    fit: "content",
    variants: [views.styles, views.searched, views.disabled, views.invalid],
    load: () =>
      import("./foundationControls").then((module) => ({ default: module.SelectExample })),
  },
  {
    id: "choice-list",
    title: { en: "ChoiceList", "zh-CN": "选项列表" },
    summary: {
      en: "Options one below the other. A digit picks one, and you can write your own.",
      "zh-CN": "竖排的选项，按数字键就能选，也可以自己填写。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/choice-list.tsx",
    fit: "column",
    variants: [views.numbered, views.multiple, views.pending],
    load: () =>
      import("./foundationChoices").then((module) => ({ default: module.ChoiceListExample })),
  },
  {
    id: "choice-field",
    title: { en: "ChoiceField", "zh-CN": "可筛选的选择项" },
    summary: {
      en: "Ticks several of many options, and keeps them while you filter.",
      "zh-CN": "从很多选项里勾选几个，筛选时已选的不会丢。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/choice-field.tsx",
    fit: "column",
    variants: [
      views.searched,
      views.withDetails,
      views.compact,
      views.multiple,
      views.empty,
      views.invalid,
    ],
    load: () =>
      import("./foundationChoices").then((module) => ({ default: module.ChoiceFieldExample })),
  },
  {
    id: "segmented-control",
    title: { en: "SegmentedControl", "zh-CN": "分段控件" },
    summary: {
      en: "Switches between a few short options.",
      "zh-CN": "在几个短选项之间切换。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/segmented-control.tsx",
    fit: "content",
    variants: [views.editable, views.counts, views.sizes, views.disabled],
    load: () =>
      import("./foundationFeedback").then((module) => ({
        default: module.SegmentedControlExample,
      })),
  },
  {
    id: "toggle-button-group",
    title: { en: "ToggleButtonGroup", "zh-CN": "切换按钮组" },
    summary: {
      en: "A row of options that turn on and off by themselves.",
      "zh-CN": "一排选项，各自打开或关闭。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/toggle-button.tsx",
    fit: "content",
    variants: [views.editable, views.disabled],
    load: () =>
      import("./foundationFeedback").then((module) => ({
        default: module.ToggleButtonGroupExample,
      })),
  },
  {
    id: "tool-strip",
    title: { en: "ToolStrip", "zh-CN": "操作工具栏" },
    summary: {
      en: "A row of tools to move through with the arrow keys.",
      "zh-CN": "一排工具，用方向键在它们之间移动。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/tool-strip.tsx",
    fit: "content",
    variants: [views.plain, views.sharing, views.disabled],
    load: () =>
      import("./foundationToolStrip").then((module) => ({ default: module.ToolStripExample })),
  },
  {
    id: "number-field",
    title: { en: "NumberField", "zh-CN": "数字输入" },
    summary: {
      en: "Type a count or step through the range with buttons and arrow keys.",
      "zh-CN": "直接输入数量，或用按钮、方向键在范围内增减。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/number-field.tsx",
    fit: "column",
    variants: [views.editable, views.disabled, views.invalid],
    load: () =>
      import("./foundationFeedback").then((module) => ({ default: module.NumberFieldExample })),
  },
  {
    id: "quantity-field",
    title: { en: "QuantityField", "zh-CN": "数量输入" },
    summary: {
      en: "How many, with a total that follows.",
      "zh-CN": "填写数量，合计随之更新。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/quantity-field.tsx",
    fit: "column",
    variants: [views.integer, views.decimal, views.liveCount, views.invalid, views.disabled],
    load: () =>
      import("./foundationNumbers").then((module) => ({ default: module.QuantityFieldExample })),
  },
  {
    id: "suggest-field",
    title: { en: "SuggestField", "zh-CN": "带建议的输入框" },
    summary: {
      en: "Write any text, or pick one of the texts already known.",
      "zh-CN": "可以写任意文字，也可以挑一个已知的。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/suggest-field.tsx",
    fit: "column",
    variants: [views.editable, views.disabled, views.invalid],
    load: () =>
      import("./foundationControls").then((module) => ({ default: module.SuggestFieldExample })),
  },
  {
    id: "limited-text-field",
    title: { en: "LimitedTextField", "zh-CN": "限长输入" },
    summary: {
      en: "Text with a limit, which shows the count once room runs out.",
      "zh-CN": "有长度上限的文字，快写满时在旁边写明已用多少。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/limited-text-field.tsx",
    fit: "column",
    variants: [views.singleLine, views.multiline, views.invalid],
    load: () =>
      import("./foundationNote").then((module) => ({ default: module.LimitedTextFieldExample })),
  },
  {
    id: "literal-field",
    title: { en: "LiteralField", "zh-CN": "原样输入" },
    summary: {
      en: "An address, a path or an identifier, kept exactly as typed.",
      "zh-CN": "输入地址、路径或标识符，拼写和大小写原样保留。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/literal-field.tsx",
    fit: "column",
    variants: [views.editable, views.withActions, views.invalid, views.readOnly],
    load: () =>
      import("./foundationNote").then((module) => ({ default: module.LiteralFieldExample })),
  },
  {
    id: "code-field",
    title: { en: "CodeField", "zh-CN": "代码输入" },
    summary: {
      en: "Takes a short piece of code and says what is wrong with it.",
      "zh-CN": "填一小段代码，格式不对会指出来。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/code-field.tsx",
    fit: "column",
    variants: [views.editable, views.short, views.invalid, views.readOnly],
    load: () => import("./foundationNote").then((module) => ({ default: module.CodeFieldExample })),
  },
  {
    id: "secret-field",
    title: { en: "SecretField", "zh-CN": "密钥输入框" },
    summary: {
      en: "Takes a key. You can look at it for a moment; it hides again when you leave.",
      "zh-CN": "输入密钥时可以看一眼，离开就重新遮住。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/secret-field.tsx",
    fit: "column",
    variants: [views.editable, views.stored, views.invalid, views.disabled],
    load: () =>
      import("./foundationControls").then((module) => ({ default: module.SecretFieldExample })),
  },
  {
    id: "saved-value-field",
    title: { en: "SavedValueField", "zh-CN": "已保存值编辑" },
    summary: {
      en: "Replace a saved value or mark it for removal. Keep restores the original.",
      "zh-CN": "替换已保存的值，或标记为待移除。选择保留可撤销移除。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/saved-value-field.tsx",
    fit: "column",
    variants: [views.stored, views.removeSaved, views.savedText, views.disabled],
    load: () =>
      import("./foundationControls").then((module) => ({ default: module.SavedValueFieldExample })),
  },
  {
    id: "folder-field",
    title: { en: "FolderField", "zh-CN": "目录输入框" },
    summary: {
      en: "Enter any path or choose a known folder by its name or location.",
      "zh-CN": "直接输入路径，或按名称和位置查找已知目录。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/folder-field.tsx",
    fit: "column",
    variants: [
      views.editable,
      views.folderTwins,
      views.unicode,
      views.empty,
      views.invalid,
      views.disabled,
    ],
    load: () =>
      import("./foundationControls").then((module) => ({ default: module.FolderFieldExample })),
  },
  {
    id: "date-time-field",
    title: { en: "DateTimeField", "zh-CN": "日期和时间" },
    summary: {
      en: "Enter a day or local time within bounds, including overnight hours.",
      "zh-CN": "在范围内选择日期或本地时间，支持跨午夜时段。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/date-time-field.tsx",
    fit: "column",
    variants: [views.calendar, views.localTime, views.overnight, views.invalid, views.disabled],
    load: () =>
      import("./foundationDateTime").then((module) => ({ default: module.DateTimeFieldExample })),
  },
  {
    id: "weekday-field",
    title: { en: "WeekdayField", "zh-CN": "星期选择" },
    summary: {
      en: "The days of a week, in the order the reader is used to.",
      "zh-CN": "选择每周的哪几天，从当地习惯的第一天排起。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/weekday-field.tsx",
    fit: "column",
    variants: [views.editable, views.disabled],
    load: () =>
      import("./foundationDateTime").then((module) => ({ default: module.WeekdayFieldExample })),
  },
  {
    id: "time-field",
    title: { en: "TimeField", "zh-CN": "时间" },
    summary: {
      en: "Write a time of day as the clock shows it, or pick it by the half hour.",
      "zh-CN": "照着时钟的样子写时间，也可以按半小时挑选。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/time-field.tsx",
    fit: "column",
    variants: [views.editable, views.disabled],
    load: () =>
      import("./foundationControls").then((module) => ({ default: module.TimeFieldExample })),
  },
  {
    id: "color-sample",
    title: { en: "ColorSample", "zh-CN": "色样" },
    summary: {
      en: "A colour and its value, one press away from the clipboard.",
      "zh-CN": "一种颜色和它的色值，点一下就能复制。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/color-sample.tsx",
    fit: "column",
    variants: [views.copyable, views.paper, views.ink],
    load: () =>
      import("./foundationColors").then((module) => ({ default: module.ColorSampleExample })),
  },
  {
    id: "color-palette",
    title: { en: "ColorPalette", "zh-CN": "色板" },
    summary: {
      en: "Use the arrow keys to try presets, enter a hex value, or open the system color picker.",
      "zh-CN": "用方向键选择预设色，也可以输入色值或打开系统取色器。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/color-palette.tsx",
    fit: "content",
    variants: [views.preset, views.custom, views.wrapped],
    load: () =>
      import("./foundationColors").then((module) => ({ default: module.ColorPaletteExample })),
  },
  {
    id: "color-field",
    title: { en: "ColorField", "zh-CN": "颜色" },
    summary: {
      en: "Write a color as its hex value, or pick it from the swatch.",
      "zh-CN": "直接写十六进制色值，也可以点色块取色。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/color-field.tsx",
    fit: "column",
    variants: [views.editable, views.disabled, views.invalid],
    load: () =>
      import("./foundationColors").then((module) => ({ default: module.ColorFieldExample })),
  },
  {
    id: "import-field",
    title: { en: "ImportField", "zh-CN": "导入文件" },
    summary: {
      en: "Choose or drop one workbook. A refused drop keeps the current selection.",
      "zh-CN": "选择或拖入一个工作簿。拖入失败时保留原选择。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/import-field.tsx",
    fit: "column",
    variants: [views.plain, views.editable, views.invalid, views.disabled],
    load: () =>
      import("./foundationFileDrop").then((module) => ({ default: module.ImportFieldExample })),
  },
  {
    id: "file-drop",
    title: { en: "FileDrop", "zh-CN": "文件拖放" },
    summary: {
      en: "Drop a local file or choose one with the keyboard.",
      "zh-CN": "拖入本地文件，也可以用键盘选择。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/file-drop.tsx",
    fit: "column",
    variants: [views.plain, views.dropCue, views.disabled],
    load: () =>
      import("./foundationFileDrop").then((module) => ({ default: module.FileDropExample })),
  },
  {
    id: "file-field",
    title: { en: "FileField", "zh-CN": "文件选择" },
    summary: {
      en: "Choose one file from disk, replace it, or take it out again.",
      "zh-CN": "从磁盘选择一个文件，再替换或移除它。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/file-field.tsx",
    fit: "column",
    variants: [views.editable, views.disabled, views.invalid],
    load: () =>
      import("./foundationControls").then((module) => ({ default: module.FileFieldExample })),
  },
  {
    id: "slider",
    title: { en: "Slider", "zh-CN": "滑块" },
    summary: {
      en: "A rough value in a range, by dragging or with the arrow keys.",
      "zh-CN": "拖动或用方向键，在范围内取一个大致的值。",
    },
    group: groups.controls,
    source: "packages/ui/src/basic/slider.tsx",
    fit: "column",
    variants: [views.continuous, views.stepped],
    load: () =>
      import("./foundationFeedback").then((module) => ({ default: module.SliderExample })),
  },
  {
    id: "range-field",
    title: { en: "RangeField", "zh-CN": "滑杆与精确输入" },
    summary: {
      en: "Drag for a rough value, then type the exact one.",
      "zh-CN": "先拖个大概，再输入准确的数。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/form.tsx",
    fit: "column",
    variants: [views.stepped, views.continuous, views.invalid, views.disabled],
    load: () =>
      import("./foundationNumbers").then((module) => ({ default: module.RangeFieldExample })),
  },
  {
    id: "flow",
    title: { en: "Flow", "zh-CN": "路径选择" },
    summary: {
      en: "The stops of a route, which stands upright when there is no room.",
      "zh-CN": "一条路线上的各站，放不下时改为竖排。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/flow.tsx",
    fit: "column",
    variants: [views.arrows, views.stops, views.disabled],
    load: () => import("./foundationPlayback").then((module) => ({ default: module.FlowExample })),
  },
  {
    id: "playback",
    title: { en: "Playback", "zh-CN": "播放控制" },
    summary: {
      en: "Play a sequence, move one step or drag to a new value.",
      "zh-CN": "播放一段变化，逐步查看或拖到新位置。",
    },
    group: groups.controls,
    source: "packages/ui/src/advanced/playback.tsx",
    fit: "column",
    variants: [views.stepPlay, views.sweep, views.paired],
    load: () =>
      import("./foundationPlayback").then((module) => ({ default: module.PlaybackExample })),
  },
  {
    id: "chip",
    title: { en: "Chip", "zh-CN": "状态标记" },
    summary: {
      en: "A state in one word, with a colour for how much it matters.",
      "zh-CN": "用一个词说明状态，颜色区分轻重。",
    },
    group: groups.feedback,
    source: "packages/ui/src/basic/chip.tsx",
    fit: "content",
    variants: [views.styles],
    load: () => import("./foundationFeedback").then((module) => ({ default: module.ChipExample })),
  },
  {
    id: "capacity-button",
    title: { en: "CapacityButton", "zh-CN": "用量按钮" },
    summary: {
      en: "A small dial of how much is used. The numbers open from it.",
      "zh-CN": "一个小圆盘显示用了多少，点开看具体数字。",
    },
    group: groups.feedback,
    source: "packages/ui/src/advanced/capacity-button.tsx",
    fit: "column",
    variants: [
      views.partialCapacity,
      views.zeroCapacity,
      views.fullCapacity,
      views.unknownCapacity,
    ],
    load: () =>
      import("./foundationFeedback").then((module) => ({ default: module.CapacityButtonExample })),
  },
  {
    id: "meter",
    title: { en: "Meter", "zh-CN": "用量表" },
    summary: {
      en: "How much is used, and how much is left.",
      "zh-CN": "用了多少，还剩多少。",
    },
    group: groups.feedback,
    source: "packages/ui/src/basic/progress-bar.tsx",
    fit: "column",
    variants: [views.sizes],
    load: () => import("./foundationFeedback").then((module) => ({ default: module.MeterExample })),
  },
  {
    id: "transfer-progress",
    title: { en: "TransferProgress", "zh-CN": "传输进度" },
    summary: {
      en: "How far a file has got. It can be stopped, and go on later.",
      "zh-CN": "文件传到哪里了，可以停下，也可以接着传。",
    },
    group: groups.feedback,
    source: "packages/ui/src/advanced/transfer-progress.tsx",
    fit: "column",
    variants: [views.running, views.stagedFile, views.lastByte],
    load: () =>
      import("./foundationFeedback").then((module) => ({
        default: module.TransferProgressExample,
      })),
  },
  {
    id: "progress",
    title: { en: "ProgressBar", "zh-CN": "进度条" },
    summary: {
      en: "How much of something is done.",
      "zh-CN": "一件事做到了百分之几。",
    },
    group: groups.feedback,
    source: "packages/ui/src/basic/progress-bar.tsx",
    fit: "column",
    variants: [views.sizes],
    load: () =>
      import("./foundationFeedback").then((module) => ({ default: module.ProgressExample })),
  },
  {
    id: "empty-state",
    title: { en: "EmptyState", "zh-CN": "空状态" },
    summary: {
      en: "What to do first when there is nothing yet.",
      "zh-CN": "还没有内容时，告诉人第一步做什么。",
    },
    group: groups.feedback,
    source: "packages/ui/src/basic/empty-state.tsx",
    fit: "column",
    variants: [views.comfortable, views.compact],
    load: () =>
      import("./foundationFeedback").then((module) => ({ default: module.EmptyStateExample })),
  },
  {
    id: "status-dot",
    title: { en: "StatusDot", "zh-CN": "状态点" },
    summary: {
      en: "A dot for a state, with or without words.",
      "zh-CN": "用一个圆点表示状态，后面可以跟文字。",
    },
    group: groups.feedback,
    source: "packages/ui/src/basic/status-dot.tsx",
    fit: "content",
    variants: [views.states, views.dots, views.wrappedStatus],
    load: () =>
      import("./foundationUpdates").then((module) => ({ default: module.StatusDotExample })),
  },
  {
    id: "notice",
    title: { en: "Notice", "zh-CN": "操作提示" },
    summary: {
      en: "What happened, and what to do next.",
      "zh-CN": "说明发生了什么，并给出下一步。",
    },
    group: groups.feedback,
    source: "packages/ui/src/basic/notice.tsx",
    fit: "column",
    variants: [views.info, views.warning, views.retry, views.success],
    load: () => import("./foundationAsync").then((module) => ({ default: module.NoticeExample })),
  },
  {
    id: "notice-tray",
    title: { en: "NoticeTray", "zh-CN": "提示栏" },
    summary: {
      en: "Notices above a draft that leave the writing alone.",
      "zh-CN": "输入框上方的提示，不打断正在写的内容。",
    },
    group: groups.feedback,
    source: "packages/ui/src/advanced/notice-tray.tsx",
    fit: "column",
    variants: [views.retry, views.warning, views.pending, views.restoreList, views.withField],
    load: () =>
      import("./foundationTray").then((module) => ({ default: module.NoticeTrayExample })),
  },
  {
    id: "async-content",
    title: { en: "AsyncContent", "zh-CN": "异步内容" },
    summary: {
      en: "Keep previous results available while retrying a failed read.",
      "zh-CN": "首次读取失败可以重试，刷新失败时保留上次的内容。",
    },
    group: groups.feedback,
    source: "packages/ui/src/advanced/async-content.tsx",
    fit: "column",
    variants: [
      views.stale,
      views.retry,
      views.loading,
      views.empty,
      views.ready,
      { id: "text-loading", title: { en: "Reading text", "zh-CN": "加载正文" } },
      { id: "text-retry", title: { en: "Retry reading text", "zh-CN": "重试读取正文" } },
    ],
    load: () =>
      import("./foundationAsync").then((module) => ({ default: module.AsyncContentExample })),
  },
  {
    id: "skeleton-form",
    title: { en: "SkeletonForm", "zh-CN": "表单占位" },
    summary: {
      en: "Holds the place of a form until it is there.",
      "zh-CN": "表单出现之前，先占好它的位置。",
    },
    group: groups.feedback,
    source: "packages/ui/src/basic/skeleton.tsx",
    fit: "column",
    variants: [views.field, views.dialog],
    load: () =>
      import("./foundationAsync").then((module) => ({ default: module.SkeletonFormExample })),
  },
  {
    id: "skeleton-list",
    title: { en: "SkeletonList", "zh-CN": "列表占位" },
    summary: {
      en: "Holds the place of a list until it is there.",
      "zh-CN": "列表出现之前，先占好它的位置。",
    },
    group: groups.feedback,
    source: "packages/ui/src/basic/skeleton.tsx",
    fit: "column",
    variants: [views.stacked, views.compact, views.singleLine],
    load: () =>
      import("./foundationAsync").then((module) => ({ default: module.SkeletonListExample })),
  },
  {
    id: "skeleton-text",
    title: { en: "SkeletonText", "zh-CN": "段落占位" },
    summary: {
      en: "Holds the place of a text until it is there.",
      "zh-CN": "文字出现之前，先占好它的位置。",
    },
    group: groups.feedback,
    source: "packages/ui/src/basic/skeleton.tsx",
    fit: "column",
    variants: [views.loading],
    load: () =>
      import("./foundationAsync").then((module) => ({ default: module.SkeletonTextExample })),
  },
  {
    id: "steps",
    title: { en: "Steps", "zh-CN": "步骤" },
    summary: {
      en: "The steps of a task: to do, under way, done.",
      "zh-CN": "一项任务的每一步：待办、进行中、已完成。",
    },
    group: groups.feedback,
    source: "packages/ui/src/advanced/steps.tsx",
    fit: "column",
    variants: [views.states],
    load: () => import("./foundationFeedback").then((module) => ({ default: module.StepsExample })),
  },
  {
    id: "step-summary",
    title: { en: "StepSummary", "zh-CN": "步骤摘要" },
    summary: {
      en: "The step under way. The others open from it.",
      "zh-CN": "只显示正在做的一步，点开看全部。",
    },
    group: groups.feedback,
    source: "packages/ui/src/advanced/step-summary.tsx",
    fit: "column",
    variants: [views.running, views.upcoming, views.stepFinished, views.scrolling],
    load: () =>
      import("./foundationFeedback").then((module) => ({ default: module.StepSummaryExample })),
  },
  {
    id: "tooltip",
    title: { en: "Tooltip", "zh-CN": "提示" },
    summary: {
      en: "A word of explanation on hover or focus.",
      "zh-CN": "悬停或聚焦时补一句说明。",
    },
    group: groups.overlays,
    source: "packages/ui/src/basic/tooltip.tsx",
    fit: "content",
    variants: [views.top, views.right, views.bottom, views.left],
    load: () =>
      import("./foundationOverlays").then((module) => ({ default: module.TooltipExample })),
  },
  {
    id: "popover",
    title: { en: "Popover", "zh-CN": "浮动面板" },
    summary: {
      en: "A little more beside a button. It closes when you press elsewhere.",
      "zh-CN": "贴着按钮展开的一小块内容，点别处就收起。",
    },
    group: groups.overlays,
    source: "packages/ui/src/basic/popover.tsx",
    fit: "content",
    variants: [views.bottom, views.top, views.right, views.left],
    load: () =>
      import("./foundationOverlays").then((module) => ({ default: module.PopoverExample })),
  },
  {
    id: "update-feed",
    title: { en: "UpdateFeed", "zh-CN": "通知列表" },
    summary: {
      en: "Open a result, mark a notice as read or clear finished work.",
      "zh-CN": "打开结果、标记已读，或一次清除已结束的项目。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/update-feed.tsx",
    fit: "content",
    variants: [views.grouped, views.running, views.scrolling, views.empty],
    load: () =>
      import("./foundationUpdates").then((module) => ({ default: module.UpdateFeedExample })),
  },
  {
    id: "glance",
    title: { en: "Glance", "zh-CN": "概览浮层" },
    summary: {
      en: "Use the arrows to browse a group. Open a note or act on it without leaving the list.",
      "zh-CN": "用方向键浏览分组，打开笔记或直接在行尾操作。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/glance.tsx",
    fit: "content",
    variants: [views.summary, views.collapsed, views.row, views.states],
    load: () => import("./foundationGlance").then((module) => ({ default: module.GlanceExample })),
  },
  {
    id: "content-dialog",
    title: { en: "ContentDialog", "zh-CN": "内容弹窗" },
    summary: {
      en: "Brings something to the front, then returns you to where you were.",
      "zh-CN": "把一块内容放到眼前，看完再回来。",
    },
    group: groups.overlays,
    source: "packages/ui/src/basic/content-dialog.tsx",
    fit: "content",
    variants: [views.trigger, views.controlled],
    load: () =>
      import("./foundationDialogs").then((module) => ({ default: module.ContentDialogExample })),
  },
  {
    id: "form-dialog",
    title: { en: "FormDialog", "zh-CN": "表单弹窗" },
    summary: {
      en: "Fill in and save. A mistake takes you to the field that has it.",
      "zh-CN": "填写后保存。出错时直接回到要改的那一项。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/form-dialog.tsx",
    fit: "content",
    variants: [views.md, views.sm, views.lg, views.invalid],
    load: () =>
      import("./foundationDialogs").then((module) => ({ default: module.FormDialogExample })),
  },
  {
    id: "confirm-button",
    title: { en: "ConfirmButton", "zh-CN": "确认按钮" },
    summary: {
      en: "Asks before it acts, for what cannot be undone.",
      "zh-CN": "先问一句再执行，用于不能撤销的操作。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/confirm-dialog.tsx",
    fit: "column",
    variants: [views.confirmation, views.pending],
    load: () =>
      import("./foundationDialogs").then((module) => ({ default: module.ConfirmButtonExample })),
  },
  {
    id: "confirm-dialog",
    title: { en: "ConfirmDialog", "zh-CN": "确认弹窗" },
    summary: {
      en: "Says what is about to happen before it does.",
      "zh-CN": "执行之前，说清楚会发生什么。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/confirm-dialog.tsx",
    fit: "content",
    variants: [views.confirmation, views.retry, views.invalidated],
    load: () =>
      import("./foundationDialogs").then((module) => ({ default: module.ConfirmDialogExample })),
  },
  {
    id: "lightbox-dialog",
    title: { en: "LightboxDialog", "zh-CN": "放大查看" },
    summary: {
      en: "Expand a document or a chart and return to its trigger.",
      "zh-CN": "放大文档或图表，关闭后回到原处。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/lightbox-dialog.tsx",
    fit: "content",
    variants: [views.document, views.figure],
    load: () =>
      import("./foundationDialogs").then((module) => ({ default: module.LightboxDialogExample })),
  },
  {
    id: "suggestion-popup",
    title: { en: "SuggestionPopup", "zh-CN": "输入建议" },
    summary: {
      en: "Type a filename or a command and insert a match without leaving the field.",
      "zh-CN": "输入文件名或命令，用方向键选择并插入匹配项，焦点留在输入框中。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/suggestion-popup.tsx",
    fit: "column",
    variants: [views.list, views.commands, views.noMatches, views.retry],
    load: () =>
      import("./foundationFiles").then((module) => ({ default: module.SuggestionPopupExample })),
  },
  {
    id: "search-overlay",
    title: { en: "SearchOverlay", "zh-CN": "快速查找" },
    summary: {
      en: "Finds one thing among everything. Enter opens it.",
      "zh-CN": "在所有内容里快速找到一条，回车打开。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/search-overlay.tsx",
    fit: "content",
    variants: [views.grouped, views.list, views.noMatches],
    load: () =>
      import("./foundationFiles").then((module) => ({ default: module.SearchOverlayExample })),
  },
  {
    id: "reader-dialog",
    title: { en: "ReaderDialog", "zh-CN": "阅读对话框" },
    summary: {
      en: "Read a passage, then decide what to do with it.",
      "zh-CN": "先读原文，再决定怎么用它。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/reader-dialog.tsx",
    fit: "content",
    variants: [views.plain, views.scrolling, views.retry],
    load: () =>
      import("./foundationOverlays").then((module) => ({ default: module.ReaderDialogExample })),
  },
  {
    id: "text-editor-dialog",
    title: { en: "TextEditorDialog", "zh-CN": "长文本编辑" },
    summary: {
      en: "Room to write something long.",
      "zh-CN": "给长文字一块大地方来写。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/text-editor-dialog.tsx",
    fit: "column",
    variants: [views.note, views.snippet, views.invalid],
    load: () =>
      import("./foundationNote").then((module) => ({ default: module.TextEditorDialogExample })),
  },
  {
    id: "copy-menu",
    title: { en: "CopyMenu", "zh-CN": "复制菜单" },
    summary: {
      en: "Copy a note or just its title, directly or from a menu.",
      "zh-CN": "一键复制笔记，或从菜单单独复制标题。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/copy-menu.tsx",
    fit: "column",
    variants: [views.menu, views.inline, views.row],
    load: () =>
      import("./foundationClipboard").then((module) => ({ default: module.CopyMenuExample })),
  },
  {
    id: "more-menu",
    title: { en: "MoreMenu", "zh-CN": "更多操作" },
    summary: {
      en: "Use a row’s menu to edit or clear a note.",
      "zh-CN": "从行尾菜单编辑或清空一条笔记。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/more-menu.tsx",
    fit: "column",
    variants: [views.row, views.pending, views.disabled],
    load: () => import("./foundationNote").then((module) => ({ default: module.MoreMenuExample })),
  },
  {
    id: "tool-button",
    title: { en: "ToolButton", "zh-CN": "工具按钮" },
    summary: {
      en: "A button of a toolbar. Its name shows on hover.",
      "zh-CN": "工具栏里的按钮，悬停看名称。",
    },
    group: groups.overlays,
    source: "packages/ui/src/basic/tool-button.tsx",
    fit: "column",
    variants: [views.plain, views.compact, views.wideName, views.disabled],
    load: () =>
      import("./foundationTools").then((module) => ({ default: module.ToolButtonExample })),
  },
  {
    id: "insert-menu",
    title: { en: "InsertMenu", "zh-CN": "插入菜单" },
    summary: {
      en: "Pick files or insert text at the saved selection.",
      "zh-CN": "选择文件或在原来的选区插入内容。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/insert-menu.tsx",
    fit: "column",
    variants: [views.plain, views.withField, views.disabled],
    load: () =>
      import("./foundationInsert").then((module) => ({ default: module.InsertMenuExample })),
  },
  {
    id: "mode-menu",
    title: { en: "ModeMenu", "zh-CN": "模式选择" },
    summary: {
      en: "Switches the mode, with what each one does.",
      "zh-CN": "切换模式，每种都写明区别。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/mode-menu.tsx",
    fit: "column",
    variants: [views.plain, views.withField, views.pending, views.retry],
    load: () => import("./foundationTools").then((module) => ({ default: module.ModeMenuExample })),
  },
  {
    id: "choice-menu",
    title: { en: "ChoiceMenu", "zh-CN": "单选菜单" },
    summary: {
      en: "Pick an item, clear the choice or open another picker.",
      "zh-CN": "选择一项、清空选择或打开另一个选择器。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/choice-menu.tsx",
    fit: "content",
    variants: [
      views.plain,
      views.withDetails,
      views.pending,
      views.createChoice,
      views.clearChoice,
      views.loading,
    ],
    load: () =>
      import("./foundationOverlays").then((module) => ({ default: module.ChoiceMenuExample })),
  },
  {
    id: "ranked-catalog-picker",
    title: { en: "RankedCatalogPicker", "zh-CN": "目录选择器" },
    summary: {
      en: "Picks from a long catalogue, with the recent ones first.",
      "zh-CN": "从很长的目录里挑一个，最近用过的排在前面。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/catalog-picker.tsx",
    fit: "content",
    variants: [views.grouped, views.plain, views.retry],
    load: () =>
      import("./foundationOverlays").then((module) => ({
        default: module.RankedCatalogPickerExample,
      })),
  },
  {
    id: "menu-actions",
    title: { en: "MenuActions", "zh-CN": "菜单操作" },
    summary: {
      en: "One set of actions, from a button, a right click or Shift+F10.",
      "zh-CN": "同一组操作，点按钮、右键或按 Shift+F10 都能打开。",
    },
    group: groups.overlays,
    source: "packages/ui/src/advanced/menu-actions.tsx",
    fit: "content",
    variants: [views.branches, views.disabled],
    load: () =>
      import("./foundationOverlays").then((module) => ({ default: module.MenuActionsExample })),
  },
  {
    id: "dropdown",
    title: { en: "Dropdown", "zh-CN": "下拉菜单" },
    summary: {
      en: "A list of actions. The dangerous ones are red.",
      "zh-CN": "点开一列操作，危险的用红色标出。",
    },
    group: groups.overlays,
    source: "packages/ui/src/basic/dropdown.tsx",
    fit: "content",
    variants: [views.editable, views.disabled],
    load: () =>
      import("./foundationOverlays").then((module) => ({ default: module.DropdownExample })),
  },
  {
    id: "disclosure",
    title: { en: "Disclosure", "zh-CN": "折叠内容" },
    summary: {
      en: "Read details in place, retain a draft or copy a value while collapsed.",
      "zh-CN": "就地展开详情，保留草稿，或在收起时复制内容。",
    },
    group: groups.overlays,
    source: "packages/ui/src/basic/disclosure.tsx",
    fit: "column",
    variants: [views.plain, views.withDetails, views.retained, views.copy],
    load: () =>
      import("./foundationOverlays").then((module) => ({ default: module.DisclosureExample })),
  },
  {
    id: "panel",
    title: { en: "Panel", "zh-CN": "面板" },
    summary: {
      en: "The frame of a page: title, filter and records.",
      "zh-CN": "一页内容的骨架：标题、筛选和记录。",
    },
    group: groups.composition,
    source: "packages/ui/src/basic/panel.tsx",
    fit: "reading",
    variants: [views.standalone, views.compact, views.page],
    load: () =>
      import("./foundationComposition").then((module) => ({ default: module.PanelExample })),
  },
  {
    id: "form",
    title: { en: "Form", "zh-CN": "表单" },
    summary: {
      en: "A set of fields and one button. A mistake is shown at its field.",
      "zh-CN": "一组字段和一个提交按钮，出错时指出是哪一项。",
    },
    group: groups.composition,
    source: "packages/ui/src/advanced/form.tsx",
    fit: "reading",
    variants: [views.editable, views.invalid],
    load: () =>
      import("./foundationComposition").then((module) => ({ default: module.FormExample })),
  },
  {
    id: "theme-choice",
    title: { en: "ThemeChoice", "zh-CN": "主题选择" },
    summary: {
      en: "Every theme shows its colours before you pick it.",
      "zh-CN": "每套主题先看到配色，再决定用哪个。",
    },
    group: groups.composition,
    source: "packages/ui/src/advanced/theme-choice.tsx",
    fit: "reading",
    variants: [views.list, views.searched],
    load: () =>
      import("./foundationColors").then((module) => ({ default: module.ThemeChoiceExample })),
  },
  {
    id: "setting-choice",
    title: { en: "SettingChoice", "zh-CN": "选项设置" },
    summary: {
      en: "Picks the value of a setting, with a search when there are many.",
      "zh-CN": "在设置里选一个值，选项多时可以搜索。",
    },
    group: groups.composition,
    source: "packages/ui/src/advanced/setting.tsx",
    fit: "reading",
    variants: [views.segmented, views.list, views.searched, views.invalid, views.disabled],
    load: () =>
      import("./foundationSettings").then((module) => ({ default: module.SettingChoiceExample })),
  },
  {
    id: "setting-switch",
    title: { en: "SettingSwitch", "zh-CN": "开关设置" },
    summary: {
      en: "Turns a setting on or off, with another try when it was not saved.",
      "zh-CN": "打开或关闭一项设置，没存上时可以重试。",
    },
    group: groups.composition,
    source: "packages/ui/src/advanced/setting.tsx",
    fit: "reading",
    variants: [views.editable, views.withActions, views.pending, views.invalid, views.disabled],
    load: () =>
      import("./foundationSettings").then((module) => ({ default: module.SettingSwitchExample })),
  },
  {
    id: "switch-matrix",
    title: { en: "SwitchMatrix", "zh-CN": "开关矩阵" },
    summary: {
      en: "Several switches to a row, in columns.",
      "zh-CN": "一行有好几个开关时，按列对齐。",
    },
    group: groups.composition,
    source: "packages/ui/src/advanced/switch-matrix.tsx",
    fit: "reading",
    variants: [views.editable, views.pending, views.disabled],
    load: () =>
      import("./foundationSettings").then((module) => ({ default: module.SwitchMatrixExample })),
  },
  {
    id: "setting-field",
    title: { en: "SettingField", "zh-CN": "单项设置" },
    summary: {
      en: "Edit or restore a value beside its name.",
      "zh-CN": "在设置名称旁编辑或恢复原值。",
    },
    group: groups.composition,
    source: "packages/ui/src/advanced/setting.tsx",
    fit: "reading",
    variants: [views.editable, views.invalid, views.disabled],
    load: () =>
      import("./foundationSettings").then((module) => ({ default: module.SettingFieldExample })),
  },
  {
    id: "setting-group",
    title: { en: "SettingGroup", "zh-CN": "组合设置" },
    summary: {
      en: "Several controls that make one setting.",
      "zh-CN": "几个控件合成一项设置。",
    },
    group: groups.composition,
    source: "packages/ui/src/advanced/setting.tsx",
    fit: "reading",
    variants: [views.editable, views.invalid, views.disabled],
    load: () =>
      import("./foundationSettings").then((module) => ({ default: module.SettingGroupExample })),
  },
  {
    id: "field-list",
    title: { en: "FieldList", "zh-CN": "可增删字段" },
    summary: {
      en: "One thing to a row, added and removed at will.",
      "zh-CN": "一行一项，随时增删。",
    },
    group: groups.composition,
    source: "packages/ui/src/advanced/field-list.tsx",
    fit: "column",
    variants: [views.pairs, views.plain, views.annotated, views.empty, views.disabled],
    load: () =>
      import("./foundationComposition").then((module) => ({ default: module.FieldListExample })),
  },
  {
    id: "revision-choice",
    title: { en: "RevisionChoice", "zh-CN": "版本选择" },
    summary: {
      en: "Compare changed words before choosing a version.",
      "zh-CN": "对照改动的字词，选择要保留的版本。",
    },
    group: groups.composition,
    source: "packages/ui/src/advanced/choice-list.tsx",
    fit: "column",
    variants: [views.editable, views.disabled],
    load: () =>
      import("./foundationComposition").then((module) => ({
        default: module.RevisionChoiceExample,
      })),
  },
  {
    id: "filter-bar",
    title: { en: "FilterBar", "zh-CN": "筛选栏" },
    summary: {
      en: "Choose a collection, search within it and narrow the results.",
      "zh-CN": "切换列表、搜索内容，再缩小结果范围。",
    },
    group: groups.lists,
    source: "packages/ui/src/advanced/filter-bar.tsx",
    fit: "column",
    variants: [views.plain, views.compact],
    load: () =>
      import("./foundationLists").then((module) => ({ default: module.FilterBarExample })),
  },
  {
    id: "filter-menu",
    title: { en: "FilterMenu", "zh-CN": "筛选菜单" },
    summary: {
      en: "Combine a single choice and an independent switch.",
      "zh-CN": "组合单选条件和独立开关。",
    },
    group: groups.lists,
    source: "packages/ui/src/advanced/filter-menu.tsx",
    fit: "content",
    variants: [views.plain, views.filtered],
    load: () =>
      import("./foundationLists").then((module) => ({ default: module.FilterMenuExample })),
  },
  {
    id: "inline-autocomplete",
    title: { en: "InlineAutocomplete", "zh-CN": "行内搜索" },
    summary: {
      en: "Navigate results from the search field and clear it to return to the original list.",
      "zh-CN": "在搜索框中用方向键选中结果，清空后返回原列表。",
    },
    group: groups.lists,
    source: "packages/ui/src/advanced/inline-autocomplete.tsx",
    fit: "column",
    variants: [views.scrolling, views.filtered, views.compact, views.noMatches],
    load: () =>
      import("./foundationLists").then((module) => ({ default: module.InlineAutocompleteExample })),
  },
  {
    id: "shortcut-list",
    title: { en: "ShortcutList", "zh-CN": "快捷键列表" },
    summary: {
      en: "Change a shortcut. A clash is named at once.",
      "zh-CN": "修改快捷键，有冲突时当场指出。",
    },
    group: groups.lists,
    source: "packages/ui/src/advanced/shortcut-list.tsx",
    fit: "reading",
    variants: [views.editable, views.stored],
    load: () =>
      import("./foundationShortcuts").then((module) => ({ default: module.ShortcutListExample })),
  },
  {
    id: "search-list",
    title: { en: "SearchList", "zh-CN": "搜索列表" },
    summary: {
      en: "Filter a scrolling list and clear an empty search from the results.",
      "zh-CN": "在滚动列表中搜索，从空结果处清除搜索。",
    },
    group: groups.lists,
    source: "packages/ui/src/advanced/search-list.tsx",
    fit: "column",
    variants: [views.scrolling, views.noMatches],
    load: () =>
      import("./foundationLists").then((module) => ({ default: module.SearchListExample })),
  },
  {
    id: "text-index",
    title: { en: "TextIndex", "zh-CN": "文本检索" },
    summary: {
      en: "Search long entries by text or location, then open the original in place.",
      "zh-CN": "按文字或位置查找条目，就地展开原文。",
    },
    group: groups.lists,
    source: "packages/ui/src/advanced/text-index.tsx",
    fit: "column",
    variants: [views.multiline, views.resultRange],
    load: () =>
      import("./foundationHistory").then((module) => ({ default: module.TextIndexExample })),
  },
  {
    id: "record-disclosure",
    title: { en: "RecordDisclosure", "zh-CN": "可展开的记录" },
    summary: {
      en: "Read an entry in place. Use its actions or retry without opening it.",
      "zh-CN": "就地展开正文，收起时仍可使用行尾操作或重试。",
    },
    group: groups.lists,
    source: "packages/ui/src/advanced/record-disclosure.tsx",
    fit: "column",
    variants: [views.row, views.menu, views.retry],
    load: () =>
      import("./foundationHistory").then((module) => ({ default: module.RecordDisclosureExample })),
  },
  {
    id: "record-entry",
    title: { en: "RecordEntry", "zh-CN": "可打开的记录" },
    summary: {
      en: "Open a record or use a separate action without activating the row.",
      "zh-CN": "打开记录，或单独使用行尾操作。",
    },
    group: groups.lists,
    source: "packages/ui/src/advanced/record-entry.tsx",
    fit: "column",
    variants: [views.row, views.menu, views.disabled],
    load: () =>
      import("./foundationHistory").then((module) => ({ default: module.RecordEntryExample })),
  },
  {
    id: "record-time",
    title: { en: "RecordTime", "zh-CN": "记录时间" },
    summary: {
      en: "A time as its place needs it. All of it shows on hover.",
      "zh-CN": "按场合写出时间，悬停看完整的。",
    },
    group: groups.lists,
    source: "packages/ui/src/basic/record-time.tsx",
    fit: "content",
    variants: [views.minutes, views.seconds],
    load: () =>
      import("./foundationHistory").then((module) => ({ default: module.RecordTimeExample })),
  },
  {
    id: "event-history",
    title: { en: "EventHistory", "zh-CN": "活动记录" },
    summary: {
      en: "Read an event, expand a note or open the original entry.",
      "zh-CN": "直接阅读记录，展开备注或打开原文。",
    },
    group: groups.lists,
    source: "packages/ui/src/advanced/event-history.tsx",
    fit: "column",
    variants: [views.minutes, views.seconds],
    load: () =>
      import("./foundationHistory").then((module) => ({ default: module.EventHistoryExample })),
  },
  {
    id: "day-sections",
    title: { en: "DaySections", "zh-CN": "按日分组" },
    summary: {
      en: "Records under their days.",
      "zh-CN": "把记录按日期分开。",
    },
    group: groups.lists,
    source: "packages/ui/src/advanced/day-sections.tsx",
    fit: "column",
    variants: [views.minutes, views.seconds, views.incremental],
    load: () =>
      import("./foundationHistory").then((module) => ({ default: module.DaySectionsExample })),
  },
  {
    id: "record-panel",
    title: { en: "RecordPanel", "zh-CN": "列表与详情" },
    summary: {
      en: "Open a row, return to it or remove it and continue at the next record.",
      "zh-CN": "从列表或链接打开详情，返回原行或移除后继续阅读。",
    },
    group: groups.lists,
    source: "packages/ui/src/advanced/record-panel.tsx",
    fit: "column",
    variants: [views.list, views.direct, views.eventList],
    load: () =>
      import("./foundationHistory").then((module) => ({ default: module.RecordPanelExample })),
  },
  {
    id: "tile-grid",
    title: { en: "TileGrid", "zh-CN": "图文网格" },
    summary: {
      en: "Icons and words in a grid.",
      "zh-CN": "图标和文字排成网格。",
    },
    group: groups.lists,
    source: "packages/ui/src/basic/records.tsx",
    fit: "reading",
    variants: [views.cards, views.unframed, views.twoColumns],
    load: () => import("./foundationLists").then((module) => ({ default: module.TileGridExample })),
  },
  {
    id: "records",
    title: { en: "Records", "zh-CN": "记录" },
    summary: {
      en: "Records, as a list or as cards.",
      "zh-CN": "一条条记录，可以排成列表，也可以排成卡片。",
    },
    group: groups.lists,
    source: "packages/ui/src/basic/records.tsx",
    fit: "reading",
    variants: [views.list, views.cards],
    load: () =>
      import("./foundationComposition").then((module) => ({ default: module.RecordsExample })),
  },
  {
    id: "folder-name",
    title: { en: "FolderName", "zh-CN": "文件夹名称" },
    summary: {
      en: "Folders of the same name show what tells them apart.",
      "zh-CN": "同名的文件夹会带上能区分它们的路径。",
    },
    group: groups.files,
    source: "packages/ui/src/basic/folder-name.tsx",
    fit: "column",
    variants: [views.plain, views.folderTwins, views.unicode],
    load: () =>
      import("./foundationNavRows").then((module) => ({ default: module.FolderNameExample })),
  },
  {
    id: "file-path",
    title: { en: "FilePath", "zh-CN": "文件路径" },
    summary: {
      en: "Keeps the file name when there is no room. Focus shows the rest.",
      "zh-CN": "放不下时优先保留文件名，聚焦看全文。",
    },
    group: groups.files,
    source: "packages/ui/src/basic/file-path.tsx",
    fit: "column",
    variants: [views.inspect, views.unicode, views.wrapped],
    load: () => import("./foundationFiles").then((module) => ({ default: module.FilePathExample })),
  },
  {
    id: "file-reference",
    title: { en: "FileReference", "zh-CN": "正文里的文件" },
    summary: {
      en: "Opens a file from the text that names it. Its words can still be selected.",
      "zh-CN": "在正文里点开提到的文件，文字仍然可以选中。",
    },
    group: groups.files,
    source: "packages/ui/src/basic/file-reference.tsx",
    fit: "column",
    variants: [views.plain],
    load: () =>
      import("./foundationFiles").then((module) => ({ default: module.FileReferenceExample })),
  },
  {
    id: "file-result",
    title: { en: "FileResult", "zh-CN": "文件结果" },
    summary: {
      en: "A file and its folder, on two lines when there is no room.",
      "zh-CN": "一个文件和它的目录，放不下时分成两行。",
    },
    group: groups.files,
    source: "packages/ui/src/basic/file-name.tsx",
    fit: "column",
    variants: [views.duplicates, views.kinds],
    load: () =>
      import("./foundationFiles").then((module) => ({ default: module.FileResultExample })),
  },
  {
    id: "file-matches",
    title: { en: "FileMatches", "zh-CN": "文件命中行" },
    summary: {
      en: "Move through matching files and lines with the arrow keys.",
      "zh-CN": "用方向键在文件和命中行之间移动，打开对应位置。",
    },
    group: groups.files,
    source: "packages/ui/src/advanced/file-matches.tsx",
    fit: "column",
    variants: [views.grouped, views.list, views.scrolling],
    load: () =>
      import("./foundationFiles").then((module) => ({ default: module.FileMatchesExample })),
  },
  {
    id: "file-changes",
    title: { en: "FileChanges", "zh-CN": "改动摘要" },
    summary: {
      en: "Open a changed file, read the totals or reveal the remaining files.",
      "zh-CN": "查看改动统计，打开单个文件或展开其余文件。",
    },
    group: groups.files,
    source: "packages/ui/src/advanced/file-changes.tsx",
    fit: "column",
    variants: [views.list, views.oneFile, views.compact],
    load: () =>
      import("./foundationReview").then((module) => ({ default: module.FileChangesExample })),
  },
  {
    id: "file-tree",
    title: { en: "FileTree", "zh-CN": "文件树" },
    summary: {
      en: "Expand folders, reveal a file or return to a row after scrolling it out of view.",
      "zh-CN": "展开目录，跳到某个文件，或在卷动后回到原来的行。",
    },
    group: groups.files,
    source: "packages/ui/src/advanced/file-tree.tsx",
    fit: "column",
    variants: [
      views.kinds,
      views.loadMoreFiles,
      views.scrolling,
      views.retry,
      views.loading,
      views.empty,
    ],
    load: () => import("./foundationTree").then((module) => ({ default: module.FileTreeExample })),
  },
  {
    id: "file-filter",
    title: { en: "FileFilter", "zh-CN": "文件筛选" },
    summary: {
      en: "Keep the original list in place while filtering by name and folder.",
      "zh-CN": "按目录或名称筛选文件，清除后回到原列表。",
    },
    group: groups.files,
    source: "packages/ui/src/advanced/file-filter.tsx",
    fit: "column",
    variants: [views.filtered, views.noMatches, views.retry, views.list],
    load: () =>
      import("./foundationFiles").then((module) => ({ default: module.FileFilterExample })),
  },
  {
    id: "conversation",
    title: { en: "Conversation", "zh-CN": "对话" },
    summary: {
      en: "A whole conversation: messages, replies and the place to write.",
      "zh-CN": "消息、回复和输入框组成的整段对话。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/conversation.tsx",
    fit: "reading",
    variants: [views.plain, views.held, views.replyActions, views.instead],
    load: () =>
      import("./foundationConversation").then((module) => ({
        default: module.ConversationExample,
      })),
  },
  {
    id: "reading-list",
    title: { en: "ReadingList", "zh-CN": "连续阅读" },
    summary: {
      en: "More keeps arriving, and the line being read stays put.",
      "zh-CN": "内容不断增加，正在读的那一行不动。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/reading-list.tsx",
    fit: "column",
    variants: [views.arrivals, views.earlier],
    load: () =>
      import("./foundationReadingList").then((module) => ({ default: module.ReadingListExample })),
  },
  {
    id: "latest-button",
    title: { en: "LatestButton", "zh-CN": "回到最新" },
    summary: {
      en: "Back to the newest, without disturbing what is being typed.",
      "zh-CN": "回到最新的内容，不影响正在输入的文字。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/latest-button.tsx",
    fit: "column",
    variants: [views.floating, views.inline],
    load: () =>
      import("./foundationReadingList").then((module) => ({ default: module.LatestButtonExample })),
  },
  {
    id: "transcript",
    title: { en: "Transcript", "zh-CN": "对话记录" },
    summary: {
      en: "Read back through messages and jump to the latest reply.",
      "zh-CN": "向上回看消息，或跳到最新回复。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/conversation.tsx",
    fit: "reading",
    variants: [views.scrolling, views.plain, views.loading],
    load: () =>
      import("./foundationConversation").then((module) => ({ default: module.TranscriptExample })),
  },
  {
    id: "sent-message",
    title: { en: "SentMessage", "zh-CN": "已发消息" },
    summary: {
      en: "Read a long message, switch between summary and original, or edit in place.",
      "zh-CN": "展开长消息，在摘要与原文之间切换，或就地编辑。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/sent-message.tsx",
    fit: "column",
    variants: [views.folding, views.summary, views.editable],
    load: () =>
      import("./foundationConversation").then((module) => ({ default: module.SentMessageExample })),
  },
  {
    id: "message-actions",
    title: { en: "MessageActions", "zh-CN": "消息操作" },
    summary: {
      en: "What can be done with a message. Most of it waits until you point at it.",
      "zh-CN": "一条消息能做的操作，大多等鼠标移上去才出现。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/message-actions.tsx",
    fit: "column",
    variants: [
      { id: "latest", title: { en: "Latest reply", "zh-CN": "最新回复" } },
      { id: "earlier", title: { en: "Earlier reply", "zh-CN": "较早回复" } },
      { id: "rated", title: { en: "Rated", "zh-CN": "已评价" } },
    ],
    load: () =>
      import("./foundationConversation").then((module) => ({
        default: module.MessageActionsExample,
      })),
  },
  {
    id: "draft-box",
    title: { en: "DraftBox", "zh-CN": "消息编辑框" },
    summary: {
      en: "Write with attachments and keep the actions in reach as the draft grows.",
      "zh-CN": "编辑消息和附件，长草稿滚动时操作仍在手边。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/draft-box.tsx",
    fit: "reading",
    variants: [
      views.plain,
      views.oneFile,
      views.scrolling,
      views.followUp,
      views.warning,
      views.loading,
      views.dropCue,
    ],
    load: () => import("./foundationDraft").then((module) => ({ default: module.DraftBoxExample })),
  },
  {
    id: "draft-actions",
    title: { en: "DraftActions", "zh-CN": "草稿操作" },
    summary: {
      en: "Send, add to work in progress or stop without losing the next draft.",
      "zh-CN": "发送、补充内容或停止，保留下一条草稿。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/draft-actions.tsx",
    fit: "column",
    variants: [
      views.plain,
      views.running,
      views.followUp,
      views.queued,
      views.pending,
      views.disabled,
      views.chooseTarget,
    ],
    load: () =>
      import("./foundationDraft").then((module) => ({ default: module.DraftActionsExample })),
  },
  {
    id: "message-field",
    title: { en: "MessageField", "zh-CN": "消息输入" },
    summary: {
      en: "Send with Enter, insert a line with Shift+Enter or stop an active task.",
      "zh-CN": "回车发送，Shift + 回车换行，或停止当前任务。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/message-field.tsx",
    fit: "column",
    variants: [views.plain, views.running, views.held, views.pending],
    load: () =>
      import("./foundationConversation").then((module) => ({
        default: module.MessageFieldExample,
      })),
  },
  {
    id: "activity-line",
    title: { en: "ActivityLine", "zh-CN": "操作记录" },
    summary: {
      en: "Read a command, inspect a file or expand a failure.",
      "zh-CN": "查看命令和文件，展开失败详情。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/activity-line.tsx",
    fit: "column",
    variants: [views.plain, views.running, views.warning],
    load: () =>
      import("./foundationConversation").then((module) => ({
        default: module.ActivityLineExample,
      })),
  },
  {
    id: "activity-text",
    title: { en: "ActivityText", "zh-CN": "操作内容" },
    summary: {
      en: "When there is no room, a path keeps its file name and a command its beginning.",
      "zh-CN": "放不下时，路径留住文件名，命令留住开头。",
    },
    group: groups.conversation,
    source: "packages/ui/src/basic/activity-text.tsx",
    fit: "column",
    variants: [views.compact, views.wrapped],
    load: () =>
      import("./foundationConversation").then((module) => ({
        default: module.ActivityTextExample,
      })),
  },
  {
    id: "activity-fold",
    title: { en: "ActivityFold", "zh-CN": "过程折叠" },
    summary: {
      en: "Steps that fold into one line when they are done.",
      "zh-CN": "做完之后，步骤收成一行，需要时再打开。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/activity-fold.tsx",
    fit: "column",
    variants: [views.running, views.plain],
    load: () =>
      import("./foundationConversation").then((module) => ({
        default: module.ActivityFoldExample,
      })),
  },
  {
    id: "activity-link",
    title: { en: "ActivityLink", "zh-CN": "操作入口" },
    summary: {
      en: "Open a separate view or stop the work from its row.",
      "zh-CN": "从行内打开独立视图或停止任务。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/activity-line.tsx",
    fit: "reading",
    variants: [views.plain, views.running],
    load: () =>
      import("./foundationConversation").then((module) => ({
        default: module.ActivityLinkExample,
      })),
  },
  {
    id: "decision-bar",
    title: { en: "DecisionBar", "zh-CN": "决策操作" },
    summary: {
      en: "Reject or allow, with the other choices in a menu beside it.",
      "zh-CN": "拒绝或允许，其余选择放在旁边的菜单里。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/decision-bar.tsx",
    fit: "column",
    variants: [views.plain, views.pending],
    load: () =>
      import("./foundationRequests").then((module) => ({ default: module.DecisionBarExample })),
  },
  {
    id: "request-card",
    title: { en: "RequestCard", "zh-CN": "待答问题" },
    summary: {
      en: "Turn between questions, fold the card away or read a long request with its answers in reach.",
      "zh-CN": "切换问题、收起卡片，或在滚动长内容时直接作答。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/request-card.tsx",
    fit: "column",
    variants: [views.paged, views.plain, views.scrolling, views.pending],
    load: () =>
      import("./foundationRequests").then((module) => ({ default: module.RequestCardExample })),
  },
  {
    id: "rating-bar",
    title: { en: "RatingBar", "zh-CN": "评价操作" },
    summary: {
      en: "Rate a response or add a comment in a dialog.",
      "zh-CN": "直接评价回复，或打开对话框补充评论。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/rating.tsx",
    fit: "content",
    variants: [views.plain, views.stored, views.pending, views.warning],
    load: () =>
      import("./foundationRating").then((module) => ({ default: module.RatingBarExample })),
  },
  {
    id: "rating-editor",
    title: { en: "RatingEditor", "zh-CN": "编辑评价" },
    summary: {
      en: "Keep the comment when changing or clearing a rating.",
      "zh-CN": "更改或清除评价时保留评论。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/rating.tsx",
    fit: "column",
    variants: [views.editable, views.pending, views.readOnly],
    load: () =>
      import("./foundationRating").then((module) => ({ default: module.RatingEditorExample })),
  },
  {
    id: "comment-list",
    title: { en: "CommentList", "zh-CN": "评论列表" },
    summary: { en: "Read a discussion and quote a message.", "zh-CN": "阅读评论，引用其中一条。" },
    group: groups.conversation,
    source: "packages/ui/src/advanced/comment-thread.tsx",
    fit: "column",
    variants: [views.plain, views.formatted],
    load: () =>
      import("./foundationComments").then((module) => ({ default: module.CommentListExample })),
  },
  {
    id: "comment-thread",
    title: { en: "CommentThread", "zh-CN": "评论串" },
    summary: {
      en: "Expand a thread, keep a reply and come back to it.",
      "zh-CN": "展开讨论，写一条回复，收起后再回来继续。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/comment-thread.tsx",
    fit: "column",
    variants: [views.collapsed, views.retained, views.resolved],
    load: () =>
      import("./foundationComments").then((module) => ({ default: module.CommentThreadExample })),
  },
  {
    id: "comment-form",
    title: { en: "CommentForm", "zh-CN": "评论表单" },
    summary: {
      en: "Write a comment, check its length and submit it from the field.",
      "zh-CN": "输入评论，检查长度，用快捷键提交。",
    },
    group: groups.conversation,
    source: "packages/ui/src/advanced/comment-form.tsx",
    fit: "column",
    variants: [views.editable, views.invalid, views.disabled],
    load: () =>
      import("./foundationComments").then((module) => ({ default: module.CommentFormExample })),
  },
  {
    id: "attachment-chip",
    title: { en: "AttachmentChip", "zh-CN": "附件项" },
    summary: {
      en: "Preview an excerpt, open its source or inspect a file in progress.",
      "zh-CN": "预览摘录、打开原文，或查看文件处理状态。",
    },
    group: groups.attachments,
    source: "packages/ui/src/basic/attachment-chip.tsx",
    fit: "content",
    variants: [views.excerpt, views.snippet, views.states],
    load: () =>
      import("./foundationAttachments").then((module) => ({
        default: module.AttachmentChipExample,
      })),
  },
  {
    id: "text-attachment",
    title: { en: "TextAttachment", "zh-CN": "文本附件" },
    summary: {
      en: "Preview a text block, edit it or move it back into the draft.",
      "zh-CN": "预览和编辑文本块，或把内容放回草稿。",
    },
    group: groups.attachments,
    source: "packages/ui/src/advanced/text-attachment.tsx",
    fit: "column",
    variants: [views.multiline, views.singleLine],
    load: () =>
      import("./foundationAttachments").then((module) => ({
        default: module.TextAttachmentExample,
      })),
  },
  {
    id: "attachment-tray",
    title: { en: "AttachmentTray", "zh-CN": "附件栏" },
    summary: {
      en: "Browse ready images together, remove attachments or inspect the sent layout.",
      "zh-CN": "连续浏览已就绪的图片，移除附件，或查看发送后的排列。",
    },
    group: groups.attachments,
    source: "packages/ui/src/advanced/attachment-tray.tsx",
    fit: "column",
    variants: [views.mixed, views.scrolling, views.sent],
    load: () =>
      import("./foundationAttachments").then((module) => ({
        default: module.AttachmentTrayExample,
      })),
  },
  {
    id: "attachment-image",
    title: { en: "AttachmentImage", "zh-CN": "附件图片" },
    summary: {
      en: "Compare an inline image, a small preview and a square thumbnail.",
      "zh-CN": "查看行内图片、小图和方形缩略图。",
    },
    group: groups.attachments,
    source: "packages/ui/src/basic/attachment-image.tsx",
    fit: "content",
    variants: [views.tile, views.compact, views.inline],
    load: () =>
      import("./foundationAttachments").then((module) => ({
        default: module.AttachmentImageExample,
      })),
  },
  {
    id: "view-launcher",
    title: { en: "ViewLauncher", "zh-CN": "视图启动器" },
    summary: {
      en: "Open a frequent view directly or browse the remaining groups.",
      "zh-CN": "直接打开常用视图，也可从更多入口选择。",
    },
    group: groups.navigation,
    source: "packages/ui/src/advanced/view-launcher.tsx",
    fit: "column",
    variants: [views.grouped, views.plain, views.withoutPrimary, views.wideName],
    load: () =>
      import("./foundationViews").then((module) => ({ default: module.ViewLauncherExample })),
  },
  {
    id: "pane-split",
    title: { en: "PaneSplit", "zh-CN": "可调分栏" },
    summary: {
      en: "Drag the handle or use arrow keys. Collapse a pane and return to the draft.",
      "zh-CN": "拖动把手或用方向键调宽，收起后再展开可继续编辑。",
    },
    group: groups.navigation,
    source: "packages/ui/src/basic/pane-split.tsx",
    fit: "reading",
    variants: [views.split, views.slides, views.collapsed, views.withRecords],
    load: () =>
      import("./foundationSplit").then((module) => ({ default: module.PaneSplitExample })),
  },
  {
    id: "retained",
    title: { en: "Retained", "zh-CN": "保留的页面" },
    summary: {
      en: "Scroll a note or change it, go to the other one and come back to it as it was.",
      "zh-CN": "滚动或修改一份笔记，切到另一份再回来，一切都停在原处。",
    },
    group: groups.navigation,
    source: "packages/ui/src/basic/retained.tsx",
    fit: "column",
    variants: [views.plain],
    load: () => import("./foundationSplit").then((module) => ({ default: module.RetainedExample })),
  },
  {
    id: "drawer",
    title: { en: "Drawer", "zh-CN": "抽屉" },
    summary: {
      en: "Brings the way around in from the side and leaves the page where it was.",
      "zh-CN": "从侧边滑出导航，原来的页面留在原处。",
    },
    group: groups.navigation,
    source: "packages/ui/src/basic/drawer.tsx",
    fit: "content",
    variants: [views.plain],
    load: () => import("./foundationSplit").then((module) => ({ default: module.DrawerExample })),
  },
  {
    id: "split-view",
    title: { en: "SplitView", "zh-CN": "分屏视图" },
    summary: {
      en: "Edit two notes, switch the active pane or return to a single view.",
      "zh-CN": "同时编辑两份笔记，切换当前视图或收回分屏。",
    },
    group: groups.navigation,
    source: "packages/ui/src/advanced/split-view.tsx",
    fit: "reading",
    variants: [views.onePane, views.split, views.extraViews],
    load: () =>
      import("./foundationSplit").then((module) => ({ default: module.SplitViewExample })),
  },
  {
    id: "content-tabs",
    title: { en: "ContentTabs", "zh-CN": "内容页签" },
    summary: {
      en: "Read one entry at a time and move past entries that are still loading.",
      "zh-CN": "按时间切换记录，用方向键跳过尚未就绪的页签。",
    },
    group: groups.navigation,
    source: "packages/ui/src/basic/content-tabs.tsx",
    fit: "column",
    variants: [views.plain, views.disabled, views.loading, views.scrolling],
    load: () =>
      import("./foundationViews").then((module) => ({ default: module.ContentTabsExample })),
  },
  {
    id: "view-tabs",
    title: { en: "ViewTabs", "zh-CN": "工作标签栏" },
    summary: {
      en: "Switch, pin, reorder and close open views without losing your place.",
      "zh-CN": "切换、固定、排序和关闭已打开的视图。",
    },
    group: groups.navigation,
    source: "packages/ui/src/advanced/view-tabs.tsx",
    fit: "reading",
    variants: [views.plain, views.duplicates, views.scrolling, views.oneFile],
    load: () => import("./foundationViews").then((module) => ({ default: module.ViewTabsExample })),
  },
  {
    id: "view-menu",
    title: { en: "ViewMenu", "zh-CN": "视图菜单" },
    summary: {
      en: "Open a view or switch among existing views.",
      "zh-CN": "打开新视图，或切换已打开的视图。",
    },
    group: groups.navigation,
    source: "packages/ui/src/advanced/view-menu.tsx",
    fit: "content",
    variants: [views.plain, views.switchViews, views.wideName],
    load: () => import("./foundationViews").then((module) => ({ default: module.ViewMenuExample })),
  },
  {
    id: "nav-list",
    title: { en: "NavList", "zh-CN": "导航列表" },
    summary: {
      en: "Shows the first few destinations. The current one always stays in sight.",
      "zh-CN": "先露出前几项，当前项始终看得见。",
    },
    group: groups.navigation,
    source: "packages/ui/src/advanced/nav-list.tsx",
    fit: "column",
    variants: [views.collapsed, views.branches, views.movable],
    load: () =>
      import("./foundationNavRows").then((module) => ({ default: module.NavListExample })),
  },
  {
    id: "nav-row",
    title: { en: "NavRow", "zh-CN": "导航行" },
    summary: {
      en: "Select an entry, inspect a clipped title or use its independent controls.",
      "zh-CN": "选择一项，查看被截断的标题，或单独操作两侧的按钮。",
    },
    group: groups.navigation,
    source: "packages/ui/src/basic/nav-row.tsx",
    fit: "column",
    variants: [
      views.plain,
      views.withDetails,
      views.withHint,
      views.navPreview,
      views.branches,
      views.wideName,
      views.disabled,
    ],
    load: () => import("./foundationNavRows").then((module) => ({ default: module.NavRowExample })),
  },
  {
    id: "nav-group",
    title: { en: "NavGroup", "zh-CN": "导航分组" },
    summary: {
      en: "Collapse a collection, reopen it or add its first entry.",
      "zh-CN": "收起和展开分组，或在空分组中添加第一条记录。",
    },
    group: groups.navigation,
    source: "packages/ui/src/basic/nav-group.tsx",
    fit: "column",
    variants: [views.plain, views.collapsed, views.empty, views.alwaysOpen],
    load: () =>
      import("./foundationNavRows").then((module) => ({ default: module.NavGroupExample })),
  },
  {
    id: "arriving-text",
    title: { en: "ArrivingText", "zh-CN": "标题更新" },
    summary: {
      en: "A title that changes smoothly in place.",
      "zh-CN": "标题换新时，在原位平滑过渡。",
    },
    group: groups.navigation,
    source: "packages/ui/src/basic/arriving-text.tsx",
    fit: "content",
    variants: [views.plain],
    load: () =>
      import("./foundationNavRows").then((module) => ({ default: module.ArrivingTextExample })),
  },
  {
    id: "jump-rail",
    title: { en: "JumpRail", "zh-CN": "阅读定位条" },
    summary: {
      en: "Preview an entry with the arrow keys, press Enter to jump or drag through the marks.",
      "zh-CN": "用方向键预览，按回车跳转，也可以沿着刻度拖动。",
    },
    group: groups.navigation,
    source: "packages/ui/src/advanced/jump-rail.tsx",
    fit: "content",
    variants: [views.compact, views.scrolling],
    load: () =>
      import("./foundationNavigation").then((module) => ({ default: module.JumpRailExample })),
  },
  {
    id: "result-pager",
    title: { en: "ResultPager", "zh-CN": "结果翻页" },
    summary: {
      en: "Move between sets of results and resume at the start of the new page.",
      "zh-CN": "逐页查看结果，翻页后从新一页开头继续读。",
    },
    group: groups.navigation,
    source: "packages/ui/src/advanced/result-pager.tsx",
    fit: "content",
    variants: [views.resultRange, views.cursor, views.pending],
    load: () =>
      import("./foundationNavigation").then((module) => ({ default: module.ResultPagerExample })),
  },
  {
    id: "page-stepper",
    title: { en: "PageStepper", "zh-CN": "翻页" },
    summary: {
      en: "Enter a page number or move one page at a time.",
      "zh-CN": "按页翻动或直接输入页码。",
    },
    group: groups.navigation,
    source: "packages/ui/src/advanced/page-stepper.tsx",
    fit: "content",
    variants: [views.compact, views.largeCount],
    load: () =>
      import("./foundationNavigation").then((module) => ({ default: module.PageStepperExample })),
  },
  {
    id: "page-overview",
    title: { en: "PageOverview", "zh-CN": "页面总览" },
    summary: {
      en: "Use the arrow keys to browse reviewed and selected pages.",
      "zh-CN": "用方向键浏览已查看和已选中的页面。",
    },
    group: groups.navigation,
    source: "packages/ui/src/advanced/page-overview.tsx",
    fit: "content",
    variants: [views.states, views.scrolling],
    load: () =>
      import("./foundationNavigation").then((module) => ({ default: module.PageOverviewExample })),
  },
  {
    id: "page-checklist",
    title: { en: "PageChecklist", "zh-CN": "选页审阅" },
    summary: {
      en: "Select pages and jump to the next page still waiting for review.",
      "zh-CN": "选页，查看页码范围，跳到下一待审页。",
    },
    group: groups.navigation,
    source: "packages/ui/src/advanced/page-checklist.tsx",
    fit: "column",
    variants: [views.multiple, views.unavailablePage, views.onePage],
    load: () =>
      import("./foundationNavigation").then((module) => ({ default: module.PageChecklistExample })),
  },
  {
    id: "page-links",
    title: { en: "PageLinks", "zh-CN": "页码链接" },
    summary: {
      en: "Choose a page from a short list or a range menu.",
      "zh-CN": "用短列表或范围菜单选择一页。",
    },
    group: groups.navigation,
    source: "packages/ui/src/advanced/page-links.tsx",
    fit: "content",
    variants: [views.compact, views.menu, views.disabled],
    load: () =>
      import("./foundationNavigation").then((module) => ({ default: module.PageLinksExample })),
  },
  {
    id: "location-links",
    title: { en: "LocationLinks", "zh-CN": "位置链接" },
    summary: {
      en: "Jump to named locations and find the current one in a menu.",
      "zh-CN": "直达指定位置，或在菜单中查看当前位置。",
    },
    group: groups.navigation,
    source: "packages/ui/src/advanced/location-links.tsx",
    fit: "content",
    variants: [views.compact, views.menu],
    load: () =>
      import("./foundationNavigation").then((module) => ({ default: module.LocationLinksExample })),
  },
  {
    id: "item-stepper",
    title: { en: "ItemStepper", "zh-CN": "逐项浏览" },
    summary: {
      en: "Step through a series or search by name and number.",
      "zh-CN": "逐项浏览，或按名称和数字搜索。",
    },
    group: groups.navigation,
    source: "packages/ui/src/advanced/page-stepper.tsx",
    fit: "column",
    variants: [views.searched, views.compact],
    load: () =>
      import("./foundationNavigation").then((module) => ({ default: module.ItemStepperExample })),
  },
  {
    id: "context-bar",
    title: { en: "ContextBar", "zh-CN": "上下文栏" },
    summary: {
      en: "Where you are. Press to go elsewhere.",
      "zh-CN": "当前所在的位置，点开可以切换。",
    },
    group: groups.navigation,
    source: "packages/ui/src/basic/context-bar.tsx",
    fit: "column",
    variants: [views.editable, views.readOnly, views.wideName, views.withActions, views.empty],
    load: () =>
      import("./foundationNavigation").then((module) => ({ default: module.ContextBarExample })),
  },
  {
    id: "view-switcher",
    title: { en: "ViewSwitcher", "zh-CN": "视图切换" },
    summary: {
      en: "Switches between views. The ones without room go into a menu.",
      "zh-CN": "在几个视图之间切换，放不下的收进菜单。",
    },
    group: groups.navigation,
    source: "packages/ui/src/advanced/view-switcher.tsx",
    fit: "column",
    variants: [views.scrolling, views.compact],
    load: () =>
      import("./foundationNavigation").then((module) => ({ default: module.ViewSwitcherExample })),
  },
  {
    id: "cell-jump",
    title: { en: "CellJump", "zh-CN": "单元格定位" },
    summary: {
      en: "Jump to a cell or correct an invalid address on the spot.",
      "zh-CN": "输入地址到达目标单元格，在原处修正无效地址。",
    },
    group: groups.navigation,
    source: "packages/ui/src/advanced/cell-jump.tsx",
    fit: "content",
    variants: [views.editable],
    load: () =>
      import("./foundationNavigation").then((module) => ({ default: module.CellJumpExample })),
  },
  {
    id: "facts",
    title: { en: "Facts", "zh-CN": "参数列表" },
    summary: {
      en: "Names and their values.",
      "zh-CN": "一组名称和它们的值。",
    },
    group: groups.data,
    source: "packages/ui/src/basic/records.tsx",
    fit: "reading",
    variants: [views.columns, views.rows, views.pairs],
    load: () => import("./foundationData").then((module) => ({ default: module.FactsExample })),
  },
  {
    id: "readout",
    title: { en: "Readout", "zh-CN": "读数" },
    summary: {
      en: "A reading and how it changed, one press away from the clipboard.",
      "zh-CN": "一个读数和它的变化，点一下就能复制。",
    },
    group: groups.data,
    source: "packages/ui/src/advanced/readout.tsx",
    fit: "column",
    variants: [views.summary, views.withDetails, views.inline, views.gaps],
    load: () => import("./foundationData").then((module) => ({ default: module.ReadoutExample })),
  },
  {
    id: "stats",
    title: { en: "Stats", "zh-CN": "关键数字" },
    summary: {
      en: "The few numbers that matter most.",
      "zh-CN": "几个最重要的数字。",
    },
    group: groups.data,
    source: "packages/ui/src/basic/records.tsx",
    fit: "reading",
    variants: [views.summary, views.gaps],
    load: () => import("./foundationData").then((module) => ({ default: module.StatsExample })),
  },
  {
    id: "table",
    title: { en: "Table", "zh-CN": "表格" },
    summary: {
      en: "Sorts and selects. The first column stays while the rest scrolls.",
      "zh-CN": "可以排序和选择，横向滚动时首列不动。",
    },
    group: groups.data,
    source: "packages/ui/src/advanced/table.tsx",
    fit: "reading",
    variants: [views.plain, views.scrolling],
    load: () => import("./foundationData").then((module) => ({ default: module.TableExample })),
  },
  {
    id: "value-table",
    title: { en: "ValueTable", "zh-CN": "数值表" },
    summary: {
      en: "Sort the crossings, then copy one row or the whole table in the order shown.",
      "zh-CN": "调整渡轮班次的顺序，复制选中行或按当前顺序复制整表。",
    },
    group: groups.data,
    source: "packages/ui/src/advanced/value-table.tsx",
    fit: "reading",
    variants: [views.copyable, views.gaps, views.plain],
    load: () =>
      import("./foundationData").then((module) => ({ default: module.ValueTableExample })),
  },
  {
    id: "report-table",
    title: { en: "ReportTable", "zh-CN": "明细报表" },
    summary: {
      en: "Open a crossing and change the order. Compare a count of zero with a missing reading.",
      "zh-CN": "展开一班渡轮，换列排序。对比零值和缺失的读数。",
    },
    group: groups.data,
    source: "packages/ui/src/advanced/report-table.tsx",
    fit: "reading",
    variants: [views.ranked, views.gaps],
    load: () =>
      import("./foundationData").then((module) => ({ default: module.ReportTableExample })),
  },
  {
    id: "cell-grid",
    title: { en: "CellGrid", "zh-CN": "单元格网格" },
    summary: {
      en: "Select a range with Shift and the arrow keys. Edit in the cell or in the field above it.",
      "zh-CN": "用 Shift 和方向键扩展选区，在格内或上方的内容栏编辑。",
    },
    group: groups.data,
    source: "packages/ui/src/advanced/cell-grid.tsx",
    fit: "reading",
    variants: [views.editable, views.lockedCells, views.scrolling, views.readOnly],
    load: () => import("./foundationData").then((module) => ({ default: module.CellGridExample })),
  },
  {
    id: "number-matrix",
    title: { en: "NumberMatrix", "zh-CN": "数值表格编辑" },
    summary: {
      en: "Rename rows and columns. Leave a reading blank or submit text to find the first invalid cell.",
      "zh-CN": "可修改行列名称。数值可以留空，提交非数字内容会定位到首个错误格。",
    },
    group: groups.data,
    source: "packages/ui/src/advanced/number-matrix.tsx",
    fit: "reading",
    variants: [views.editable, views.unnamed, views.scrolling, views.readOnly],
    load: () =>
      import("./foundationPlots").then((module) => ({ default: module.NumberMatrixExample })),
  },
  {
    id: "stat-switch",
    title: { en: "StatSwitch", "zh-CN": "指标切换" },
    summary: {
      en: "Several totals. Pick the one to look at.",
      "zh-CN": "几个总计，选中一个看它的细节。",
    },
    group: groups.data,
    source: "packages/ui/src/advanced/stat-switch.tsx",
    fit: "reading",
    variants: [views.states],
    load: () =>
      import("./foundationData").then((module) => ({ default: module.StatSwitchExample })),
  },
  {
    id: "metric-trend",
    title: { en: "MetricTrend", "zh-CN": "指标趋势" },
    summary: {
      en: "Switch the measure, preview a day and select it to keep its figures.",
      "zh-CN": "切换指标，移动到某天预览，选中后保留当天的读数。",
    },
    group: groups.data,
    source: "packages/ui/src/advanced/metric-trend.tsx",
    fit: "reading",
    variants: [views.plain, views.pinnedPoint, views.singlePoint],
    load: () =>
      import("./foundationPlots").then((module) => ({ default: module.MetricTrendExample })),
  },
  {
    id: "plot",
    title: { en: "Plot", "zh-CN": "交互图表" },
    summary: {
      en: "Read a gap in a line, compare intervals and inspect a compact series.",
      "zh-CN": "查看折线的缺口、比较区间，或逐点查看紧凑图。",
    },
    group: groups.data,
    source: "packages/ui/src/advanced/plot.tsx",
    fit: "reading",
    variants: [views.gaps, views.intervals, views.compact],
    load: () => import("./foundationPlots").then((module) => ({ default: module.PlotExample })),
  },
  {
    id: "frame-canvas",
    title: { en: "FrameCanvas", "zh-CN": "对象画布" },
    summary: {
      en: "Select a frame, move it or resize it with the pointer or keyboard.",
      "zh-CN": "选择对象，用指针或键盘移动和调整大小。",
    },
    group: groups.data,
    source: "packages/ui/src/advanced/frame-canvas.tsx",
    fit: "reading",
    variants: [views.editable, views.rotated, views.readOnly],
    load: () =>
      import("./foundationPlayback").then((module) => ({ default: module.FrameCanvasExample })),
  },
  {
    id: "diagram",
    title: { en: "Diagram", "zh-CN": "交互图形" },
    summary: {
      en: "Select a point on a route or move a radius or height with the keyboard.",
      "zh-CN": "选中路线上的站点，或用键盘调节半径和高度。",
    },
    group: groups.data,
    source: "packages/ui/src/advanced/diagram.tsx",
    fit: "column",
    variants: [views.stops, views.radius, views.vertical],
    load: () =>
      import("./foundationPlayback").then((module) => ({ default: module.DiagramExample })),
  },
  {
    id: "inline-literal",
    title: { en: "InlineLiteral", "zh-CN": "行内原文" },
    summary: {
      en: "Read an identifier in a sentence or copy a value that wraps across lines.",
      "zh-CN": "查看句子中的标识符，复制折成多行的原始值。",
    },
    group: groups.reading,
    source: "packages/ui/src/basic/literal-block.tsx",
    fit: "column",
    variants: [views.inline, views.copyable, views.wrapped],
    load: () =>
      import("./foundationLiterals").then((module) => ({ default: module.InlineLiteralExample })),
  },
  {
    id: "literal-block",
    title: { en: "LiteralBlock", "zh-CN": "原文片段" },
    summary: {
      en: "Inspect a command or diagnostic as written and copy its exact text.",
      "zh-CN": "按原样查看命令或诊断信息，复制时保留空白。",
    },
    group: groups.reading,
    source: "packages/ui/src/basic/literal-block.tsx",
    fit: "column",
    variants: [views.short, views.unwrapped, views.wrapped, views.retry],
    load: () =>
      import("./foundationLiterals").then((module) => ({ default: module.LiteralBlockExample })),
  },
  {
    id: "literal-change",
    title: { en: "LiteralChange", "zh-CN": "原文替换" },
    summary: {
      en: "Compare exact values, including replacement with empty text.",
      "zh-CN": "查看替换前后的原文，包括替换为空。",
    },
    group: groups.reading,
    source: "packages/ui/src/basic/literal-block.tsx",
    fit: "column",
    variants: [views.replacement, views.cleared, views.long],
    load: () =>
      import("./foundationLiterals").then((module) => ({ default: module.LiteralChangeExample })),
  },
  {
    id: "resource-link",
    title: { en: "ResourceLink", "zh-CN": "资料链接" },
    summary: {
      en: "Open a named source or read its original address.",
      "zh-CN": "打开来源，或查看它的原始地址。",
    },
    group: groups.reading,
    source: "packages/ui/src/basic/resource-link.tsx",
    fit: "column",
    variants: [views.withDetails, views.plain, views.readOnly, views.inline],
    load: () =>
      import("./foundationReading").then((module) => ({ default: module.ResourceLinkExample })),
  },
  {
    id: "source-details",
    title: { en: "SourceDetails", "zh-CN": "原文详情" },
    summary: {
      en: "Reveal the original text and copy it with its line breaks intact.",
      "zh-CN": "展开查看原文，复制时保留原有换行。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/source-details.tsx",
    fit: "reading",
    variants: [views.short, views.long],
    load: () =>
      import("./foundationReading").then((module) => ({ default: module.SourceDetailsExample })),
  },
  {
    id: "code-block",
    title: { en: "CodeBlock", "zh-CN": "代码阅读" },
    summary: {
      en: "Read, select and copy code. Long lines can wrap.",
      "zh-CN": "阅读、选择和复制代码，长行可以换行。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/code-block.tsx",
    fit: "reading",
    variants: [views.short, views.long],
    load: () => import("./foundationReading").then((module) => ({ default: module.CodeExample })),
  },
  {
    id: "address-bar",
    title: { en: "AddressBar", "zh-CN": "地址栏" },
    summary: {
      en: "Try a different opening option, edit the address or step through page history.",
      "zh-CN": "切换打开方式、修改地址或回到前一页。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/address-bar.tsx",
    fit: "column",
    variants: [views.launch, views.ready, views.invalid, views.pending],
    load: () =>
      import("./foundationAddress").then((module) => ({ default: module.AddressBarExample })),
  },
  {
    id: "find-bar",
    title: { en: "FindBar", "zh-CN": "页内查找" },
    summary: {
      en: "Finds words on this page, forwards and back.",
      "zh-CN": "在当前页里找文字，前后跳转。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/find-bar.tsx",
    fit: "column",
    variants: [views.matches, views.forward, views.pending],
    load: () => import("./foundationFind").then((module) => ({ default: module.FindBarExample })),
  },
  {
    id: "code-menu",
    title: { en: "CodeMenu", "zh-CN": "代码菜单" },
    summary: {
      en: "Jump to a line and change how long lines wrap.",
      "zh-CN": "跳转到行，切换长行自动换行。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/code-menu.tsx",
    fit: "reading",
    variants: [views.line, views.short],
    load: () =>
      import("./foundationReview").then((module) => ({ default: module.CodeMenuExample })),
  },
  {
    id: "edit-list",
    title: { en: "EditList", "zh-CN": "修改清单" },
    summary: {
      en: "Read field changes, open their targets or choose a few edits.",
      "zh-CN": "逐条查看修改，跳到对应位置或勾选需要的项目。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/edit-list.tsx",
    fit: "column",
    variants: [views.list, views.multiple, views.incremental, views.pending],
    load: () => import("./foundationEdits").then((module) => ({ default: module.EditListExample })),
  },
  {
    id: "text-diff",
    title: { en: "TextDiff", "zh-CN": "文本对比" },
    summary: {
      en: "Inspect the differences or read either complete version.",
      "zh-CN": "对照差异，切换查看前后两个完整版本。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/text-diff.tsx",
    fit: "reading",
    variants: [views.plain, views.snippet, views.unchanged],
    load: () => import("./foundationEdits").then((module) => ({ default: module.TextDiffExample })),
  },
  {
    id: "inline-diff",
    title: { en: "InlineDiff", "zh-CN": "行内对比" },
    summary: {
      en: "Compare a short phrase or replace a complete passage.",
      "zh-CN": "在正文里标出改动，大段替换分行显示。",
    },
    group: groups.reading,
    source: "packages/ui/src/basic/inline-diff.tsx",
    fit: "content",
    variants: [views.plain, views.replacement, views.unchanged],
    load: () =>
      import("./foundationEdits").then((module) => ({ default: module.InlineDiffExample })),
  },
  {
    id: "diff-file-list",
    title: { en: "DiffFileList", "zh-CN": "改动文件列表" },
    summary: {
      en: "Open files with matching names and return to the same path.",
      "zh-CN": "按目录区分同名文件，阅读完回到原来的行。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/diff-files.tsx",
    fit: "reading",
    variants: [views.list, views.direct],
    load: () =>
      import("./foundationReview").then((module) => ({ default: module.DiffFileListExample })),
  },
  {
    id: "diff-file-header",
    title: { en: "DiffFileHeader", "zh-CN": "改动文件标题" },
    summary: {
      en: "Inspect a previous name or focus a shortened path.",
      "zh-CN": "查看旧文件名，聚焦查看完整的长路径。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/diff-files.tsx",
    fit: "column",
    variants: [views.renamed, views.compact],
    load: () =>
      import("./foundationReview").then((module) => ({ default: module.DiffFileHeaderExample })),
  },
  {
    id: "patch-reader",
    title: { en: "PatchReader", "zh-CN": "单文件对比" },
    summary: {
      en: "Read one file, switch columns, wrap long lines or inspect a file type change.",
      "zh-CN": "阅读单个文件的补丁，切换并排对比与自动换行，查看文件类型变化。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/patch-reader.tsx",
    fit: "reading",
    variants: [
      views.unified,
      views.split,
      views.typeChange,
      views.renamed,
      views.binary,
      views.unchanged,
    ],
    load: () =>
      import("./foundationReview").then((module) => ({ default: module.PatchReaderExample })),
  },
  {
    id: "patch-preview",
    title: { en: "PatchPreview", "zh-CN": "改动预览" },
    summary: {
      en: "Read a patch, collapse a file or inspect a rename.",
      "zh-CN": "阅读补丁、折起单个文件，查看改名前后的路径。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/file-edit.tsx",
    fit: "reading",
    variants: [views.list, views.oneFile, views.inline],
    load: () =>
      import("./foundationReview").then((module) => ({ default: module.PatchPreviewExample })),
  },
  {
    id: "file-edit",
    title: { en: "FileEdit", "zh-CN": "编辑预览" },
    summary: {
      en: "Compare proposed text with an excerpt, a new file or unchanged text.",
      "zh-CN": "对照一段文字的修改，或查看新建和内容未变的文件。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/file-edit.tsx",
    fit: "reading",
    variants: [views.excerpt, views.newFile, views.unchanged],
    load: () =>
      import("./foundationReview").then((module) => ({ default: module.FileEditExample })),
  },
  {
    id: "review-controls",
    title: { en: "ReviewControls", "zh-CN": "对比工具栏" },
    summary: {
      en: "Jump to a file, put both versions side by side, fold them all.",
      "zh-CN": "跳到某个文件、左右对照、全部折起。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/review-controls.tsx",
    fit: "reading",
    variants: [views.list, views.split, views.oneFile],
    load: () =>
      import("./foundationReview").then((module) => ({ default: module.ReviewControlsExample })),
  },
  {
    id: "review-jump",
    title: { en: "ReviewJump", "zh-CN": "文件跳转" },
    summary: {
      en: "Find a changed file by name or folder and move focus there.",
      "zh-CN": "按名称或目录查找改动文件，将焦点移到所选文件。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/review-jump.tsx",
    fit: "column",
    variants: [views.list, views.scrolling],
    load: () =>
      import("./foundationReview").then((module) => ({ default: module.ReviewJumpExample })),
  },
  {
    id: "review-body",
    title: { en: "ReviewBody", "zh-CN": "文件对比" },
    summary: {
      en: "Every changed file in one place. A half-written comment survives the folding.",
      "zh-CN": "一次看完所有改动的文件。折起一个，写到一半的评论还在。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/review.tsx",
    fit: "reading",
    variants: [views.list, views.split],
    load: () =>
      import("./foundationReview").then((module) => ({ default: module.ReviewBodyExample })),
  },
  {
    id: "review-note",
    title: { en: "ReviewNote", "zh-CN": "行内评论" },
    summary: {
      en: "Read a comment in place or with its file and line number.",
      "zh-CN": "查看行内评论或带文件和行号的评论。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/review-note.tsx",
    fit: "column",
    variants: [views.inline, views.editable],
    load: () =>
      import("./foundationReview").then((module) => ({ default: module.ReviewNoteExample })),
  },
  {
    id: "review-note-editor",
    title: { en: "ReviewNoteEditor", "zh-CN": "评论编辑器" },
    summary: {
      en: "Write a comment. ⌘ Enter saves it, Esc leaves.",
      "zh-CN": "写一条评论，⌘ 回车保存，Esc 退出。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/review-note.tsx",
    fit: "column",
    variants: [views.empty, views.retained, views.pending],
    load: () =>
      import("./foundationReview").then((module) => ({ default: module.ReviewNoteEditorExample })),
  },
  {
    id: "passage-reader",
    title: { en: "PassageReader", "zh-CN": "原文选段" },
    summary: {
      en: "Select text, extend a line range with Shift or follow an existing selection.",
      "zh-CN": "拖选文字、按住 Shift 扩选行，或定位到已有选段。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/passage-reader.tsx",
    fit: "reading",
    variants: [views.range, views.plain, views.characters],
    load: () =>
      import("./foundationSelection").then((module) => ({ default: module.PassageReaderExample })),
  },
  {
    id: "selection-popover",
    title: { en: "SelectionPopover", "zh-CN": "划词操作" },
    summary: {
      en: "Drag across a passage or press Shift+F10 in the reader.",
      "zh-CN": "拖选一段原文，或在原文上按 Shift+F10。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/selection-popover.tsx",
    fit: "column",
    variants: [views.plain, views.scrolling],
    load: () =>
      import("./foundationSelection").then((module) => ({
        default: module.SelectionPopoverExample,
      })),
  },
  {
    id: "selection-bar",
    title: { en: "SelectionBar", "zh-CN": "选区操作" },
    summary: {
      en: "Change the selection, inspect it and clear it to return to the source.",
      "zh-CN": "调整选择并查看内容，清除后回到原处。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/selection-bar.tsx",
    fit: "column",
    variants: [views.plain, views.disabled],
    load: () =>
      import("./foundationSelection").then((module) => ({ default: module.SelectionBarExample })),
  },
  {
    id: "edit-bar",
    title: { en: "EditBar", "zh-CN": "编辑操作栏" },
    summary: {
      en: "Undo, save or discard a draft. Saving points to the first invalid field.",
      "zh-CN": "撤销、保存或放弃草稿。保存时可定位到首个错误字段。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/edit-bar.tsx",
    fit: "reading",
    variants: [views.editable, views.invalid, views.pending],
    load: () => import("./foundationBlocks").then((module) => ({ default: module.EditBarExample })),
  },
  {
    id: "editor-surface",
    title: { en: "EditorSurface", "zh-CN": "编辑区" },
    summary: {
      en: "Undo an edit from the document or its inspector. Escape clears the selection.",
      "zh-CN": "在正文和属性栏中都能撤销编辑。按 Escape 取消选择。",
    },
    group: groups.reading,
    source: "packages/ui/src/basic/editor-surface.tsx",
    fit: "reading",
    variants: [views.inspector, views.editorOnly],
    load: () =>
      import("./foundationBlocks").then((module) => ({ default: module.EditorSurfaceExample })),
  },
  {
    id: "block-editor",
    title: { en: "BlockEditor", "zh-CN": "分段编辑" },
    summary: {
      en: "Select a paragraph, edit it in place or restore a deletion.",
      "zh-CN": "选中段落，就地编辑或恢复删除的内容。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/block-editor.tsx",
    fit: "reading",
    variants: [views.editable, views.states, views.readOnly],
    load: () =>
      import("./foundationBlocks").then((module) => ({ default: module.BlockEditorExample })),
  },
  {
    id: "reading-block",
    title: { en: "ReadingBlock", "zh-CN": "局部阅读" },
    summary: {
      en: "Shows a part of what is long. Select all stays inside it.",
      "zh-CN": "内容太长时先显示一部分，全选只选这一块。",
    },
    group: groups.reading,
    source: "packages/ui/src/basic/reading-block.tsx",
    fit: "column",
    variants: [views.plain, views.scrolling, views.selectableText],
    load: () =>
      import("./foundationScrolling").then((module) => ({ default: module.ReadingBlockExample })),
  },
  {
    id: "scroll-region",
    title: { en: "ScrollRegion", "zh-CN": "滚动阅读区" },
    summary: {
      en: "What does not fit scrolls in its own box, from the keyboard too.",
      "zh-CN": "放不下的内容在自己的框里滚动，用键盘也能滚。",
    },
    group: groups.reading,
    source: "packages/ui/src/basic/scroll-region.tsx",
    fit: "column",
    variants: [views.inline, views.monthLinks],
    load: () =>
      import("./foundationScrolling").then((module) => ({ default: module.ScrollRegionExample })),
  },
  {
    id: "scroll-frame",
    title: { en: "ScrollFrame", "zh-CN": "滚动视口" },
    summary: {
      en: "The rows scroll and their heading stays.",
      "zh-CN": "行在滚，表头不动。",
    },
    group: groups.reading,
    source: "packages/ui/src/basic/scroll-frame.tsx",
    fit: "column",
    variants: [views.scrolling],
    load: () =>
      import("./foundationScrolling").then((module) => ({ default: module.ScrollFrameExample })),
  },
  {
    id: "scroll-shadow",
    title: { en: "ScrollShadow", "zh-CN": "滚动边缘" },
    summary: {
      en: "An edge that fades says there is more that way.",
      "zh-CN": "边缘淡出的一侧，说明那边还有内容。",
    },
    group: groups.reading,
    source: "packages/ui/src/basic/scroll-shadow.tsx",
    fit: "column",
    variants: [views.sideScroll, views.downScroll],
    load: () =>
      import("./foundationScrolling").then((module) => ({ default: module.ScrollShadowExample })),
  },
  {
    id: "table-reader",
    title: { en: "TableReader", "zh-CN": "表格阅读器" },
    summary: {
      en: "Scroll to a row or column and expand the table to continue reading there.",
      "zh-CN": "滚动到一行或一列，放大表格后从原处接着读。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/table-reader.tsx",
    fit: "reading",
    variants: [views.compact, views.wideTable, views.scrolling],
    load: () =>
      import("./foundationReading").then((module) => ({ default: module.TableReaderExample })),
  },
  {
    id: "markdown",
    title: { en: "Markdown", "zh-CN": "正文排版" },
    summary: {
      en: "Read a text that somebody wrote in Markdown, as a page, a message or a record.",
      "zh-CN": "阅读用 Markdown 写成的文字，可以是整页、一条消息，也可以是一条记录。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/markdown.tsx",
    fit: "reading",
    variants: [views.document, views.reply, views.record],
    load: () =>
      import("./foundationReading").then((module) => ({ default: module.MarkdownExample })),
  },
  {
    id: "callout",
    title: { en: "Callout", "zh-CN": "提示块" },
    summary: {
      en: "A part of a text that deserves attention.",
      "zh-CN": "正文里需要特别留意的一段。",
    },
    group: groups.reading,
    source: "packages/ui/src/basic/callout.tsx",
    fit: "content",
    variants: [views.note, views.tip, views.important, views.warning, views.caution],
    load: () =>
      import("./foundationReading").then((module) => ({ default: module.CalloutExample })),
  },
  {
    id: "figure-frame",
    title: { en: "FigureFrame", "zh-CN": "正文插图" },
    summary: {
      en: "A drawing between paragraphs. One that does not fit reaches past the text, then scrolls.",
      "zh-CN": "段落之间的图形。放不下时先伸到正文两侧，再滚动。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/figure-frame.tsx",
    fit: "reading",
    variants: [views.sideScroll, views.downScroll],
    load: () =>
      import("./foundationReading").then((module) => ({ default: module.FigureFrameExample })),
  },
  {
    id: "figure-viewer",
    title: { en: "FigureViewer", "zh-CN": "图形查看器" },
    summary: {
      en: "Select text in a diagram, zoom in and hold Space to drag the view.",
      "zh-CN": "选取图中文字、放大细节，或按住空格拖动图形。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/figure-viewer.tsx",
    fit: "reading",
    variants: [views.sideScroll, views.downScroll],
    load: () =>
      import("./foundationReading").then((module) => ({ default: module.FigureViewerExample })),
  },
  {
    id: "image",
    title: { en: "EvidenceImage", "zh-CN": "图片" },
    summary: {
      en: "Inspect a picture up close or read its name if it cannot be displayed.",
      "zh-CN": "放大查看图片，图片损坏时仍可读到它的名称。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/evidence-image.tsx",
    fit: "reading",
    variants: [views.thumbnail, views.viewport, views.damaged],
    load: () => import("./foundationReading").then((module) => ({ default: module.ImageExample })),
  },
  {
    id: "async-image",
    title: { en: "AsyncImage", "zh-CN": "异步图片" },
    summary: {
      en: "An image that is read when needed, with another try when that fails.",
      "zh-CN": "需要时才读取的图片，读不到可以重试。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/async-image.tsx",
    fit: "reading",
    variants: [views.ready, views.loading, views.retry, views.damaged, views.missingImage],
    load: () =>
      import("./foundationReading").then((module) => ({ default: module.AsyncImageExample })),
  },
  {
    id: "image-grid",
    title: { en: "ImageGrid", "zh-CN": "图片网格" },
    summary: {
      en: "Thumbnails that open in full.",
      "zh-CN": "一组缩略图，点开看大图。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/image-grid.tsx",
    fit: "reading",
    variants: [views.gallery, views.single, views.pending, views.retry],
    load: () =>
      import("./foundationReading").then((module) => ({ default: module.ImageGridExample })),
  },
  {
    id: "image-gallery",
    title: { en: "ImageGallery", "zh-CN": "图片查看器" },
    summary: {
      en: "Look at an image up close, and go on with the arrow keys.",
      "zh-CN": "放大看图，用方向键看下一张。",
    },
    group: groups.reading,
    source: "packages/ui/src/advanced/image-preview.tsx",
    fit: "content",
    variants: [views.gallery, views.single, views.retry],
    load: () =>
      import("./foundationReading").then((module) => ({ default: module.ImageGalleryExample })),
  },
];

/** A component stands on the shelf that its folder in the library names. */
export const foundationStories: readonly ComponentStory[] = components.map((story) => ({
  ...story,
  kind: story.source.startsWith("packages/ui/src/basic/") ? "basic" : "advanced",
}));
