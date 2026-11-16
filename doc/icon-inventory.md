# 图标清单（按模块）

由 `frontend/scripts/icon-inventory.mjs` 从 `frontend/src` 的 `@ant-design/icons` 用法生成：**改完图标请重跑它**，不要手改本文件。

- 不同的**词**（import 时的别名，也就是代码里写的那个名字）：**170**
- 不同的**图形**：**99**
- 引用次数合计：**424**
- 尺寸与颜色写在同一个文件里：`ICON_SIZE`（widget/sm/md/lg/xl）与 `ICON_DISPLAY`（tile/hero），颜色只取 `palette.*`。
- 规则：**一个词只能指一个图形**（反过来可以，一个图形可以被多个词用，例如钟表 = 待处理 / 时钟 / 排期）。
  由 `frontend/src/components/icons.test.ts` 把关，词分叉时它会报出两个图形与涉及的文件。

```bash
cd frontend && node scripts/icon-inventory.mjs > ../doc/icon-inventory.md
```

## 总览

| 模块 | 词 | 引用 |
|---|---|---|
| `modules/recruit` | 90 | 185 |
| `src/components` | 25 | 33 |
| `modules/project` | 15 | 27 |
| `src/pages` | 14 | 25 |
| `modules/employee` | 16 | 24 |
| `modules/recruit_report` | 15 | 23 |
| `modules/allocation` | 12 | 17 |
| `modules/asset` | 13 | 15 |
| `modules/invoice` | 12 | 15 |
| `modules/organization` | 11 | 13 |
| `modules/user` | 10 | 13 |
| `modules/report` | 7 | 9 |
| `modules/wecom` | 5 | 7 |
| `modules/company` | 6 | 6 |
| `modules/audit` | 4 | 4 |
| `modules/settlement` | 4 | 4 |
| `modules/workplace` | 3 | 3 |
| `modules/tools` | 1 | 1 |
| `` | 0 | 0 |
| `api` | 0 | 0 |
| `hooks` | 0 | 0 |
| `modules/district` | 0 | 0 |
| `modules/position_config` | 0 | 0 |
| `modules/tech_stack_config` | 0 | 0 |
| `src/app` | 0 | 0 |
| `src/layouts` | 0 | 0 |
| `src/theme` | 0 | 0 |
| `src/ui` | 0 | 0 |
| `store` | 0 | 0 |
| `test` | 0 | 0 |
| `utils` | 0 | 0 |

## modules/recruit

- `DeleteIcon` ×13 — DeleteOutlined
- `RefreshIcon` ×11 — ReloadOutlined
- `EditIcon` ×9 — EditOutlined
- `UploadIcon` ×8 — UploadOutlined
- `AddIcon` ×7 — PlusOutlined
- `LinkIcon` ×7 — LinkOutlined
- `CopyIcon` ×6 — CopyOutlined
- `SparkleIcon` ×5 — ThunderboltOutlined
- `StarIcon` ×5 — StarOutlined
- `CloseIcon` ×4 — CloseOutlined
- `RecycleIcon` ×4 — SyncOutlined
- `AcceptIcon` ×3 — CheckOutlined
- `DoneIcon` ×3 — CheckCircleOutlined
- `JobIcon` ×3 — ProjectOutlined
- `PendingIcon` ×3 — ClockCircleOutlined
- `PrintIcon` ×3 — PrinterOutlined
- `SendIcon` ×3 — SendOutlined
- `ArrowForwardIcon` ×2 — ArrowRightOutlined
- `BadgeIcon` ×2 — IdcardOutlined
- `ClockIcon` ×2 — ClockCircleOutlined
- `EmailIcon` ×2 — MailOutlined
- `EventIcon` ×2 — CalendarOutlined
- `FailIcon` ×2 — CloseCircleOutlined
- `FilterIcon` ×2 — FilterOutlined
- `OfferIcon` ×2 — FileTextOutlined
- `OpenIcon` ×2 — ExportOutlined
- `ParseIcon` ×2 — ThunderboltOutlined
- `PassIcon` ×2 — CheckCircleOutlined
- `PersonAddIcon` ×2 — UserAddOutlined
- `RecordIcon` ×2 — CheckSquareOutlined
- `RestoreIcon` ×2 — UndoOutlined
- `SafetyCertificateOutlined` ×2 — SafetyCertificateOutlined
- `ActivateIcon` — PlayCircleOutlined
- `AddedIcon` — CheckOutlined
- `BatchRestoreIcon` — HistoryOutlined
- `BatchUploadIcon` — FileAddOutlined
- `BrowseIcon` — FileSearchOutlined
- `BulbIcon` — BulbOutlined
- `CalendarIcon` — CalendarOutlined
- `CheckIcon` — CheckOutlined
- `CheckOutlined` — CheckOutlined
- `ClockCircleOutlined` — ClockCircleOutlined
- `CollapseIcon` — UpOutlined
- `DownIcon` — ArrowDownOutlined
- `DownloadIcon` — DownloadOutlined
- `ExamGradedIcon` — AuditOutlined
- `ExamSentIcon` — FileTextOutlined
- `ExamSubmittedIcon` — CheckSquareOutlined
- `ExpandIcon` — DownOutlined
- `ExpiryIcon` — HourglassOutlined
- `FeedbackIcon` — CommentOutlined
- `FindIcon` — SolutionOutlined
- `FullscreenOutlined` — FullscreenOutlined
- `GradeIcon` — ExperimentOutlined
- `HistoryIcon` — HistoryOutlined
- `HoldIcon` — QuestionCircleOutlined
- `LinkOffIcon` — DisconnectOutlined
- `NextIcon` — RightOutlined
- `NoShowIcon` — ExclamationCircleOutlined
- `NoteIcon` — MessageOutlined
- `PdfIcon` — FilePdfOutlined
- `PersonIcon` — UserOutlined
- `PhoneIcon` — PhoneOutlined
- `PlaceIcon` — EnvironmentOutlined
- `PrevIcon` — LeftOutlined
- `ProjectIcon` — ProjectOutlined
- `PurgeIcon` — ClearOutlined
- `ReanalyzeIcon` — ThunderboltOutlined
- `RedoOutlined` — RedoOutlined
- `RejectIcon` — CloseOutlined
- `RemoveIcon` — DeleteOutlined
- `ReviewIcon` — AuditOutlined
- `SalaryIcon` — MoneyCollectOutlined
- `SampleIcon` — ThunderboltOutlined
- `SchoolIcon` — ReadOutlined
- `ScoreIcon` — ThunderboltOutlined
- `SearchIcon` — SearchOutlined
- `SendOutlined` — SendOutlined
- `ShieldIcon` — SafetyOutlined
- `SignIcon` — EditOutlined
- `StarFilled` — StarFilled
- `StarOutlined` — StarOutlined
- `ThunderboltOutlined` — ThunderboltOutlined
- `TrashIcon` — DeleteOutlined
- `UpIcon` — ArrowUpOutlined
- `WarnIcon` — ExclamationCircleOutlined
- `WarningIcon` — WarningOutlined
- `WecomIcon` — WechatOutlined
- `WithdrawIcon` — StopOutlined
- `WorkHistoryIcon` — ContainerOutlined

## src/components

- `CheckOutlined` ×3 — CheckOutlined
- `CloseOutlined` ×3 — CloseOutlined
- `RightOutlined` ×3 — RightOutlined
- `DownOutlined` ×2 — DownOutlined
- `SettingOutlined` ×2 — SettingOutlined
- `ApartmentOutlined` — ApartmentOutlined
- `BankOutlined` — BankOutlined
- `BarChartOutlined` — BarChartOutlined
- `ContactsOutlined` — ContactsOutlined
- `ControlOutlined` — ControlOutlined
- `DashboardOutlined` — DashboardOutlined
- `DownloadOutlined` — DownloadOutlined
- `FolderOutlined` — FolderOutlined
- `InboxOutlined` — InboxOutlined
- `InfoCircleOutlined` — InfoCircleOutlined
- `LeftOutlined` — LeftOutlined
- `MenuOutlined` — MenuOutlined
- `NextIcon` — RightOutlined
- `PrevIcon` — LeftOutlined
- `SearchOutlined` — SearchOutlined
- `SolutionOutlined` — SolutionOutlined
- `SwapOutlined` — SwapOutlined
- `TeamOutlined` — TeamOutlined
- `ToolOutlined` — ToolOutlined
- `UploadOutlined` — UploadOutlined

## modules/project

- `EditIcon` ×4 — EditOutlined
- `AddIcon` ×2 — PlusOutlined
- `DeleteIcon` ×2 — DeleteOutlined
- `DownloadIcon` ×2 — DownloadOutlined
- `MatchIcon` ×2 — TeamOutlined
- `RecruitIcon` ×2 — SolutionOutlined
- `RefreshIcon` ×2 — ReloadOutlined
- `SearchIcon` ×2 — SearchOutlined
- `SwapIcon` ×2 — SwapOutlined
- `UploadIcon` ×2 — UploadOutlined
- `InvoiceIcon` — FileTextOutlined
- `LeaveIcon` — MinusCircleOutlined
- `LinkIcon` — LinkOutlined
- `StarFilledIcon` — StarFilled
- `StarIcon` — StarOutlined

## src/pages

- `AddIcon` ×4 — PlusOutlined
- `DeleteIcon` ×4 — DeleteOutlined
- `UploadIcon` ×4 — UploadOutlined
- `EditIcon` ×3 — EditOutlined
- `CheckCircleOutlineIcon` — CheckCircleOutlined
- `ClientIcon` — ShopOutlined
- `DownloadIcon` — DownloadOutlined
- `DragIndicatorIcon` — HolderOutlined
- `FolderIcon` — FolderOutlined
- `JobIcon` — ProjectOutlined
- `OwnStaffIcon` — IdcardOutlined
- `PeopleIcon` — TeamOutlined
- `SettingsSuggestIcon` — SettingOutlined
- `StorageIcon` — DatabaseOutlined

## modules/employee

- `DeleteOutlineIcon` ×4 — DeleteOutlined
- `AttachFileIcon` ×3 — PaperClipOutlined
- `EditOutlined` ×2 — EditOutlined
- `LogoutOutlined` ×2 — LogoutOutlined
- `ProjectOutlined` ×2 — ProjectOutlined
- `AddIcon` — PlusOutlined
- `DeleteIcon` — DeleteOutlined
- `DeleteOutlined` — DeleteOutlined
- `DownloadOutlined` — DownloadOutlined
- `FilterOutlined` — FilterOutlined
- `LaptopOutlined` — LaptopOutlined
- `PlusOutlined` — PlusOutlined
- `ReloadOutlined` — ReloadOutlined
- `SyncOutlined` — SyncOutlined
- `UploadOutlined` — UploadOutlined
- `WarningOutlined` — WarningOutlined

## modules/recruit_report

- `ResumeIcon` ×4 — FileTextOutlined
- `ClockIcon` ×2 — ClockCircleOutlined
- `CloseOutlined` ×2 — CloseOutlined
- `DoneIcon` ×2 — CheckCircleOutlined
- `NoShowIcon` ×2 — ExclamationCircleOutlined
- `SparkleIcon` ×2 — ThunderboltOutlined
- `DownloadOutlined` — DownloadOutlined
- `GroupsIcon` — TeamOutlined
- `HistoryIcon` — HistoryOutlined
- `JobIcon` — ProjectOutlined
- `OfferIcon` — FileTextOutlined
- `PassIcon` — CheckCircleOutlined
- `PeopleIcon` — TeamOutlined
- `RiskIcon` — CalendarOutlined
- `ScheduleIcon` — ClockCircleOutlined

## modules/allocation

- `AddIcon` ×3 — PlusOutlined
- `EditIcon` ×2 — EditOutlined
- `PinIcon` ×2 — PushpinFilled
- `RefreshIcon` ×2 — ReloadOutlined
- `DeleteIcon` — DeleteOutlined
- `DownloadIcon` — DownloadOutlined
- `FilterIcon` — FilterOutlined
- `InfoOutlinedIcon` — InfoCircleOutlined
- `LeaveIcon` — MinusCircleOutlined
- `PinOutlinedIcon` — PushpinOutlined
- `RemarkIcon` — FileTextOutlined
- `WarningIcon` — WarningOutlined

## modules/asset

- `AssignIcon` ×2 — UserAddOutlined
- `UnassignIcon` ×2 — UserDeleteOutlined
- `AddIcon` — PlusOutlined
- `DeleteIcon` — DeleteOutlined
- `DownloadIcon` — DownloadOutlined
- `EditIcon` — EditOutlined
- `MoreVertIcon` — MoreOutlined
- `OutboundIcon` — LogoutOutlined
- `RefreshIcon` — ReloadOutlined
- `RepairEndIcon` — CheckCircleOutlined
- `RepairIcon` — ToolOutlined
- `SearchOutlined` — SearchOutlined
- `UploadIcon` — UploadOutlined

## modules/invoice

- `AddIcon` ×2 — PlusOutlined
- `DeleteIcon` ×2 — DeleteOutlined
- `DownloadIcon` ×2 — DownloadOutlined
- `CopyIcon` — CopyOutlined
- `DeleteOutlined` — DeleteOutlined
- `EditIcon` — EditOutlined
- `EditOutlined` — EditOutlined
- `LinkIcon` — LinkOutlined
- `PlusOutlined` — PlusOutlined
- `ProjectImportIcon` — FolderOpenOutlined
- `RefreshIcon` — ReloadOutlined
- `VoidIcon` — StopOutlined

## modules/organization

- `AddIcon` ×2 — PlusOutlined
- `AdjustDeptIcon` ×2 — SwapOutlined
- `ChevronRightIcon` — RightOutlined
- `DeleteIcon` — DeleteOutlined
- `DragIndicatorIcon` — HolderOutlined
- `EditIcon` — EditOutlined
- `ExpandMoreIcon` — DownOutlined
- `HiddenIcon` — EyeInvisibleOutlined
- `MoreVertIcon` — MoreOutlined
- `RefreshIcon` — ReloadOutlined
- `UploadIcon` — UploadOutlined

## modules/user

- `AddIcon` ×2 — PlusOutlined
- `DeleteIcon` ×2 — DeleteOutlined
- `EditIcon` ×2 — EditOutlined
- `BlockIcon` — StopOutlined
- `CopyIcon` — CopyOutlined
- `EnableIcon` — CheckCircleOutlined
- `LinkIcon` — LinkOutlined
- `MoreVertIcon` — MoreOutlined
- `RefreshIcon` — ReloadOutlined
- `RoleIcon` — SafetyCertificateOutlined

## modules/report

- `NodeCollapseOutlined` ×2 — NodeCollapseOutlined
- `NodeExpandOutlined` ×2 — NodeExpandOutlined
- `DownloadOutlined` — DownloadOutlined
- `OkIcon` — CheckCircleOutlined
- `ReloadOutlined` — ReloadOutlined
- `TrendingDownIcon` — FallOutlined
- `TrendingUpIcon` — RiseOutlined

## modules/wecom

- `ApproveIcon` ×2 — CheckOutlined
- `RejectIcon` ×2 — CloseOutlined
- `ApproveAllIcon` — CheckSquareOutlined
- `RefreshIcon` — ReloadOutlined
- `SyncIcon` — CloudDownloadOutlined

## modules/company

- `AddIcon` — PlusOutlined
- `BlockIcon` — StopOutlined
- `DeleteIcon` — DeleteOutlined
- `EditIcon` — EditOutlined
- `EnableIcon` — CheckCircleOutlined
- `StarIcon` — StarOutlined

## modules/audit

- `CopyIcon` — CopyOutlined
- `DownloadIcon` — DownloadOutlined
- `FilterIcon` — FilterOutlined
- `RefreshIcon` — ReloadOutlined

## modules/settlement

- `AddIcon` — PlusOutlined
- `DownloadIcon` — DownloadOutlined
- `LockIcon` — LockOutlined
- `RefreshIcon` — ReloadOutlined

## modules/workplace

- `AddIcon` — PlusOutlined
- `DeleteIcon` — DeleteOutlined
- `EditIcon` — EditOutlined

## modules/tools

- `InvoiceIcon` — FileTextOutlined

## 


## api


## hooks


## modules/district


## modules/position_config


## modules/tech_stack_config


## src/app


## src/layouts


## src/theme


## src/ui


## store


## test


## utils


