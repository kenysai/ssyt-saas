// The icon vocabulary: every icon the app may use, under the word the screens say it with.
//
// One word, one drawing — `DeleteIcon` is always the same glyph, in every file (a drawing may be shared by
// several words: a clock is 待处理, 时钟 and 排期). Words are what the code reads as, so `icon={<DoneIcon />}` in
// a review says what it means; `src/components/icons.test.ts` fails if a word is ever pointed at two drawings,
// and if an icon is imported from anywhere but this file.
//
// Sizes come from here too (`ICON_SIZE`), so a picture does not carry its own magic number: `md` is what sits
// with body text, `xl` what sits in a dialog or section heading, `widget` the small marks inside a dense control.

export {
  CheckOutlined as AcceptIcon,
  PlayCircleOutlined as ActivateIcon,
  CheckOutlined as AddedIcon,
  PlusOutlined as AddIcon,
  SwapOutlined as AdjustDeptIcon,
  ApartmentOutlined,
  CheckSquareOutlined as ApproveAllIcon,
  CheckOutlined as ApproveIcon,
  ArrowRightOutlined as ArrowForwardIcon,
  UserAddOutlined as AssignIcon,
  PaperClipOutlined as AttachFileIcon,
  IdcardOutlined as BadgeIcon,
  BankOutlined,
  BarChartOutlined,
  HistoryOutlined as BatchRestoreIcon,
  FileAddOutlined as BatchUploadIcon,
  StopOutlined as BlockIcon,
  FileSearchOutlined as BrowseIcon,
  BulbOutlined as BulbIcon,
  CalendarOutlined as CalendarIcon,
  CheckCircleOutlined as CheckCircleOutlineIcon,
  CheckOutlined as CheckIcon,
  CheckOutlined,
  RightOutlined as ChevronRightIcon,
  ShopOutlined as ClientIcon,
  ClockCircleOutlined,
  ClockCircleOutlined as ClockIcon,
  CloseOutlined as CloseIcon,
  CloseOutlined,
  UpOutlined as CollapseIcon,
  ContactsOutlined,
  ControlOutlined,
  CopyOutlined as CopyIcon,
  DashboardOutlined,
  DeleteOutlined as DeleteIcon,
  DeleteOutlined,
  DeleteOutlined as DeleteOutlineIcon,
  CheckCircleOutlined as DoneIcon,
  ArrowDownOutlined as DownIcon,
  DownloadOutlined as DownloadIcon,
  DownloadOutlined,
  DownOutlined,
  HolderOutlined as DragIndicatorIcon,
  EditOutlined as EditIcon,
  EditOutlined,
  MailOutlined as EmailIcon,
  CheckCircleOutlined as EnableIcon,
  CalendarOutlined as EventIcon,
  AuditOutlined as ExamGradedIcon,
  FileTextOutlined as ExamSentIcon,
  CheckSquareOutlined as ExamSubmittedIcon,
  DownOutlined as ExpandIcon,
  DownOutlined as ExpandMoreIcon,
  HourglassOutlined as ExpiryIcon,
  CloseCircleOutlined as FailIcon,
  CommentOutlined as FeedbackIcon,
  FilterOutlined as FilterIcon,
  FilterOutlined,
  SolutionOutlined as FindIcon,
  FolderOutlined as FolderIcon,
  FolderOutlined,
  FullscreenOutlined,
  ExperimentOutlined as GradeIcon,
  TeamOutlined as GroupsIcon,
  EyeInvisibleOutlined as HiddenIcon,
  HistoryOutlined as HistoryIcon,
  QuestionCircleOutlined as HoldIcon,
  InboxOutlined,
  InfoCircleOutlined,
  InfoCircleOutlined as InfoOutlinedIcon,
  FileTextOutlined as InvoiceIcon,
  ProjectOutlined as JobIcon,
  LaptopOutlined,
  MinusCircleOutlined as LeaveIcon,
  LeftOutlined,
  LinkOutlined as LinkIcon,
  DisconnectOutlined as LinkOffIcon,
  LockOutlined as LockIcon,
  LogoutOutlined,
  TeamOutlined as MatchIcon,
  MenuOutlined,
  MoreOutlined as MoreVertIcon,
  RightOutlined as NextIcon,
  NodeCollapseOutlined,
  NodeExpandOutlined,
  ExclamationCircleOutlined as NoShowIcon,
  MessageOutlined as NoteIcon,
  FileTextOutlined as OfferIcon,
  CheckCircleOutlined as OkIcon,
  ExportOutlined as OpenIcon,
  LogoutOutlined as OutboundIcon,
  IdcardOutlined as OwnStaffIcon,
  ThunderboltOutlined as ParseIcon,
  CheckCircleOutlined as PassIcon,
  FilePdfOutlined as PdfIcon,
  ClockCircleOutlined as PendingIcon,
  TeamOutlined as PeopleIcon,
  UserAddOutlined as PersonAddIcon,
  UserOutlined as PersonIcon,
  PhoneOutlined as PhoneIcon,
  PushpinFilled as PinIcon,
  PushpinOutlined as PinOutlinedIcon,
  EnvironmentOutlined as PlaceIcon,
  PlusOutlined,
  LeftOutlined as PrevIcon,
  PrinterOutlined as PrintIcon,
  ProjectOutlined as ProjectIcon,
  FolderOpenOutlined as ProjectImportIcon,
  ProjectOutlined,
  ClearOutlined as PurgeIcon,
  ThunderboltOutlined as ReanalyzeIcon,
  CheckSquareOutlined as RecordIcon,
  SolutionOutlined as RecruitIcon,
  SyncOutlined as RecycleIcon,
  RedoOutlined,
  ReloadOutlined as RefreshIcon,
  CloseOutlined as RejectIcon,
  ReloadOutlined,
  FileTextOutlined as RemarkIcon,
  DeleteOutlined as RemoveIcon,
  CheckCircleOutlined as RepairEndIcon,
  ToolOutlined as RepairIcon,
  UndoOutlined as RestoreIcon,
  FileTextOutlined as ResumeIcon,
  AuditOutlined as ReviewIcon,
  RightOutlined,
  CalendarOutlined as RiskIcon,
  SafetyCertificateOutlined as RoleIcon,
  SafetyCertificateOutlined,
  MoneyCollectOutlined as SalaryIcon,
  ThunderboltOutlined as SampleIcon,
  ClockCircleOutlined as ScheduleIcon,
  ReadOutlined as SchoolIcon,
  ThunderboltOutlined as ScoreIcon,
  SearchOutlined as SearchIcon,
  SearchOutlined,
  SendOutlined as SendIcon,
  SendOutlined,
  SettingOutlined,
  SettingOutlined as SettingsSuggestIcon,
  SafetyOutlined as ShieldIcon,
  EditOutlined as SignIcon,
  SolutionOutlined,
  ThunderboltOutlined as SparkleIcon,
  StarFilled,
  StarFilled as StarFilledIcon,
  StarOutlined as StarIcon,
  StarOutlined,
  DatabaseOutlined as StorageIcon,
  SwapOutlined as SwapIcon,
  SwapOutlined,
  CloudDownloadOutlined as SyncIcon,
  SyncOutlined,
  TeamOutlined,
  ThunderboltOutlined,
  ToolOutlined,
  DeleteOutlined as TrashIcon,
  FallOutlined as TrendingDownIcon,
  RiseOutlined as TrendingUpIcon,
  UserDeleteOutlined as UnassignIcon,
  ArrowUpOutlined as UpIcon,
  UploadOutlined as UploadIcon,
  UploadOutlined,
  StopOutlined as VoidIcon,
  ExclamationCircleOutlined as WarnIcon,
  WarningOutlined as WarningIcon,
  WarningOutlined,
  WechatOutlined as WecomIcon,
  StopOutlined as WithdrawIcon,
  ContainerOutlined as WorkHistoryIcon,
} from '@ant-design/icons'

/** The words above, as a type: what a prop that takes an icon word should accept. */

// How big a picture is, said in words instead of numbers at the call site. `md` is what sits with body text; the
// sizes exist because a picture does not have a font size of its own — it copies the text it stands in, and these
// are the steps the app actually uses.
export const ICON_SIZE = {
  // A small mark inside a dense control: a cascader arrow, a badge on a calendar chip.
  widget: 10,
  // With caption text.
  sm: 12,
  // With body text — the default.
  md: 14,
  // With body1 text, in a toolbar or a tree row.
  lg: 16,
  // In a dialog or section heading, and for KPI figures.
  xl: 20,
} as const

/** Standalone pictures whose size belongs to the layout rather than to the text beside them. */
export const ICON_DISPLAY = {
  // The illustration of a drop zone, and the tile of a tool.
  tile: 32,
  // The one large mark a public page shows for its outcome.
  hero: 64,
} as const

export type IconSize = keyof typeof ICON_SIZE
export type IconDisplay = keyof typeof ICON_DISPLAY

/** What a prop that takes an icon word accepts (e.g. a table column's `icon`). */
export type IconWord =
  | 'AcceptIcon'
  | 'ActivateIcon'
  | 'AddedIcon'
  | 'AddIcon'
  | 'AdjustDeptIcon'
  | 'ApartmentOutlined'
  | 'ApproveAllIcon'
  | 'ApproveIcon'
  | 'ArrowForwardIcon'
  | 'AssignIcon'
  | 'AttachFileIcon'
  | 'BadgeIcon'
  | 'BankOutlined'
  | 'BarChartOutlined'
  | 'BatchRestoreIcon'
  | 'BatchUploadIcon'
  | 'BlockIcon'
  | 'BrowseIcon'
  | 'BulbIcon'
  | 'CalendarIcon'
  | 'CheckCircleOutlineIcon'
  | 'CheckIcon'
  | 'CheckOutlined'
  | 'ChevronRightIcon'
  | 'ClientIcon'
  | 'ClockCircleOutlined'
  | 'ClockIcon'
  | 'CloseIcon'
  | 'CloseOutlined'
  | 'CollapseIcon'
  | 'ContactsOutlined'
  | 'ControlOutlined'
  | 'CopyIcon'
  | 'DashboardOutlined'
  | 'DeleteIcon'
  | 'DeleteOutlined'
  | 'DeleteOutlineIcon'
  | 'DoneIcon'
  | 'DownIcon'
  | 'DownloadIcon'
  | 'DownloadOutlined'
  | 'DownOutlined'
  | 'DragIndicatorIcon'
  | 'EditIcon'
  | 'EditOutlined'
  | 'EmailIcon'
  | 'EnableIcon'
  | 'EventIcon'
  | 'ExamGradedIcon'
  | 'ExamSentIcon'
  | 'ExamSubmittedIcon'
  | 'ExpandIcon'
  | 'ExpandMoreIcon'
  | 'ExpiryIcon'
  | 'FailIcon'
  | 'FeedbackIcon'
  | 'FilterIcon'
  | 'FilterOutlined'
  | 'FindIcon'
  | 'FolderIcon'
  | 'FolderOutlined'
  | 'FullscreenOutlined'
  | 'GradeIcon'
  | 'GroupsIcon'
  | 'HiddenIcon'
  | 'HistoryIcon'
  | 'HoldIcon'
  | 'InboxOutlined'
  | 'InfoCircleOutlined'
  | 'InfoOutlinedIcon'
  | 'InvoiceIcon'
  | 'JobIcon'
  | 'LaptopOutlined'
  | 'LeaveIcon'
  | 'LeftOutlined'
  | 'LinkIcon'
  | 'LinkOffIcon'
  | 'LockIcon'
  | 'LogoutOutlined'
  | 'MatchIcon'
  | 'MenuOutlined'
  | 'MoreVertIcon'
  | 'NextIcon'
  | 'NodeCollapseOutlined'
  | 'NodeExpandOutlined'
  | 'NoShowIcon'
  | 'NoteIcon'
  | 'OfferIcon'
  | 'OkIcon'
  | 'OpenIcon'
  | 'OutboundIcon'
  | 'OwnStaffIcon'
  | 'ParseIcon'
  | 'PassIcon'
  | 'PdfIcon'
  | 'PendingIcon'
  | 'PeopleIcon'
  | 'PersonAddIcon'
  | 'PersonIcon'
  | 'PhoneIcon'
  | 'PinIcon'
  | 'PinOutlinedIcon'
  | 'PlaceIcon'
  | 'PlusOutlined'
  | 'PrevIcon'
  | 'PrintIcon'
  | 'ProjectIcon'
  | 'ProjectImportIcon'
  | 'ProjectOutlined'
  | 'PurgeIcon'
  | 'ReanalyzeIcon'
  | 'RecordIcon'
  | 'RecruitIcon'
  | 'RecycleIcon'
  | 'RedoOutlined'
  | 'RefreshIcon'
  | 'RejectIcon'
  | 'ReloadOutlined'
  | 'RemarkIcon'
  | 'RemoveIcon'
  | 'RepairEndIcon'
  | 'RepairIcon'
  | 'RestoreIcon'
  | 'ResumeIcon'
  | 'ReviewIcon'
  | 'RightOutlined'
  | 'RiskIcon'
  | 'RoleIcon'
  | 'SafetyCertificateOutlined'
  | 'SalaryIcon'
  | 'SampleIcon'
  | 'ScheduleIcon'
  | 'SchoolIcon'
  | 'ScoreIcon'
  | 'SearchIcon'
  | 'SearchOutlined'
  | 'SendIcon'
  | 'SendOutlined'
  | 'SettingOutlined'
  | 'SettingsSuggestIcon'
  | 'ShieldIcon'
  | 'SignIcon'
  | 'SolutionOutlined'
  | 'SparkleIcon'
  | 'StarFilled'
  | 'StarFilledIcon'
  | 'StarIcon'
  | 'StarOutlined'
  | 'StorageIcon'
  | 'SwapIcon'
  | 'SwapOutlined'
  | 'SyncIcon'
  | 'SyncOutlined'
  | 'TeamOutlined'
  | 'ThunderboltOutlined'
  | 'ToolOutlined'
  | 'TrashIcon'
  | 'TrendingDownIcon'
  | 'TrendingUpIcon'
  | 'UnassignIcon'
  | 'UpIcon'
  | 'UploadIcon'
  | 'UploadOutlined'
  | 'VoidIcon'
  | 'WarnIcon'
  | 'WarningIcon'
  | 'WarningOutlined'
  | 'WecomIcon'
  | 'WithdrawIcon'
  | 'WorkHistoryIcon'
