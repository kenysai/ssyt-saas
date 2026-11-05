import { lazy, Suspense } from 'react'
import { BrowserRouter, Routes, Route, Navigate, Outlet, useLocation } from 'react-router-dom'
import { MainLayout } from '@/layouts/MainLayout'
import { AuthLayout } from '@/layouts/AuthLayout'
import { useAuthStore } from '@/store/authStore'
import { useTranslation } from 'react-i18next'
import { Box, Typography } from '@mui/material'
import { PageFallback } from '@/components/PageFallback'

// Page components are named exports, so map them onto `default` for React.lazy.
const Dashboard = lazy(() => import('@/pages/Dashboard').then((m) => ({ default: m.Dashboard })))
const Login = lazy(() => import('@/pages/Login').then((m) => ({ default: m.Login })))
const PersonalSettingsPage = lazy(() => import('@/pages/SettingsPage').then((m) => ({ default: m.PersonalSettingsPage })))
const SystemSettingsPage = lazy(() => import('@/pages/SettingsPage').then((m) => ({ default: m.SystemSettingsPage })))
const WeComBindCallbackPage = lazy(() => import('@/pages/WeComBindCallbackPage').then((m) => ({ default: m.WeComBindCallbackPage })))
const ActivatePage = lazy(() => import('@/modules/user/pages/ActivatePage').then((m) => ({ default: m.ActivatePage })))
const ClientListPage = lazy(() => import('@/modules/project/pages/ClientListPage').then((m) => ({ default: m.ClientListPage })))
const SyncReviewPage = lazy(() => import('@/modules/wecom/pages/SyncReviewPage').then((m) => ({ default: m.SyncReviewPage })))
const DepartmentsPage = lazy(() => import('@/modules/organization/pages/DepartmentsPage').then((m) => ({ default: m.DepartmentsPage })))
const EmployeeListPage = lazy(() => import('@/modules/employee/pages/EmployeeListPage').then((m) => ({ default: m.EmployeeListPage })))
const ProjectListPage = lazy(() => import('@/modules/project/pages/ProjectListPage').then((m) => ({ default: m.ProjectListPage })))
const AllocationListPage = lazy(() => import('@/modules/allocation/pages/AllocationListPage').then((m) => ({ default: m.AllocationListPage })))
const AllocationChangeLogPage = lazy(() => import('@/modules/allocation/pages/AllocationChangeLogPage').then((m) => ({ default: m.AllocationChangeLogPage })))
const RecruitReportPage = lazy(() => import('@/modules/recruit_report/pages/RecruitReportPage').then((m) => ({ default: m.RecruitReportPage })))
const CandidateListPage = lazy(() => import('@/modules/recruit/pages/CandidateListPage').then((m) => ({ default: m.CandidateListPage })))
const TrashPage = lazy(() => import('@/modules/recruit/pages/TrashPage').then((m) => ({ default: m.TrashPage })))
const ResumeArchivePage = lazy(() => import('@/modules/recruit/pages/ResumeArchivePage').then((m) => ({ default: m.ResumeArchivePage })))
const TalentPoolPage = lazy(() => import('@/modules/recruit/pages/TalentPoolPage').then((m) => ({ default: m.TalentPoolPage })))
const JobListPage = lazy(() => import('@/modules/recruit/pages/JobListPage').then((m) => ({ default: m.JobListPage })))
const ProjectTeamListPage = lazy(() => import('@/modules/recruit/pages/ProjectTeamListPage').then((m) => ({ default: m.ProjectTeamListPage })))
const RecruitSettingsPage = lazy(() => import('@/modules/recruit/pages/RecruitSettingsPage').then((m) => ({ default: m.RecruitSettingsPage })))
const KanbanPage = lazy(() => import('@/modules/recruit/pages/KanbanPage').then((m) => ({ default: m.KanbanPage })))
const InterviewCalendarPage = lazy(() => import('@/modules/recruit/pages/InterviewCalendarPage').then((m) => ({ default: m.InterviewCalendarPage })))
const InterviewFeedbackPage = lazy(() => import('@/modules/recruit/pages/public/InterviewFeedbackPage').then((m) => ({ default: m.InterviewFeedbackPage })))
const OnboardingOverviewPage = lazy(() => import('@/modules/recruit/pages/OnboardingOverviewPage').then((m) => ({ default: m.OnboardingOverviewPage })))
const ExamPage = lazy(() => import('@/modules/recruit/pages/public/ExamPage').then((m) => ({ default: m.ExamPage })))
const OfferPublicPage = lazy(() => import('@/modules/recruit/pages/OfferPublicPage').then((m) => ({ default: m.OfferPublicPage })))
const EmployeeAllocationReport = lazy(() => import('@/modules/report/pages/EmployeeAllocationReport').then((m) => ({ default: m.EmployeeAllocationReport })))
const BenchOverloadReport = lazy(() => import('@/modules/report/pages/BenchOverloadReport').then((m) => ({ default: m.BenchOverloadReport })))
const ClientManmonthReport = lazy(() => import('@/modules/report/pages/ClientManmonthReport').then((m) => ({ default: m.ClientManmonthReport })))
const ProjectSummaryReport = lazy(() => import('@/modules/report/pages/ProjectSummaryReport').then((m) => ({ default: m.ProjectSummaryReport })))
const ProjectChurnReport = lazy(() => import('@/modules/report/pages/ProjectChurnReport').then((m) => ({ default: m.ProjectChurnReport })))
const CertificationCoverageReport = lazy(() => import('@/modules/report/pages/CertificationCoverageReport').then((m) => ({ default: m.CertificationCoverageReport })))
const DepartmentSummaryReport = lazy(() => import('@/modules/report/pages/DepartmentSummaryReport').then((m) => ({ default: m.DepartmentSummaryReport })))
const HeadcountStructureReport = lazy(() => import('@/modules/report/pages/HeadcountStructureReport').then((m) => ({ default: m.HeadcountStructureReport })))
const MonthlyTrendReport = lazy(() => import('@/modules/report/pages/MonthlyTrendReport').then((m) => ({ default: m.MonthlyTrendReport })))
const SettlementPage = lazy(() => import('@/modules/settlement/pages/SettlementPage').then((m) => ({ default: m.SettlementPage })))
const UserListPage = lazy(() => import('@/modules/user/pages/UserListPage').then((m) => ({ default: m.UserListPage })))
const AssetListPage = lazy(() => import('@/modules/asset/pages/AssetListPage').then((m) => ({ default: m.AssetListPage })))
const AssetReportPage = lazy(() => import('@/modules/asset/pages/AssetReportPage').then((m) => ({ default: m.AssetReportPage })))
const ToolboxPage = lazy(() => import('@/modules/tools/pages/ToolboxPage').then((m) => ({ default: m.ToolboxPage })))
const InvoiceToolPage = lazy(() => import('@/modules/invoice/pages/InvoiceToolPage').then((m) => ({ default: m.InvoiceToolPage })))

// Route to menu code mapping
const routeMenuMap: Record<string, string> = {
  '/': 'menu:dashboard',
  '/departments': 'menu:departments',
  '/employees': 'menu:employees',
  '/projects': 'menu:projects',
  '/allocation': 'menu:allocation',
  '/hr': 'menu:hr',
  '/assets': 'menu:assets',
  '/assets/list': 'menu:assets',
  '/assets/report': 'menu:assets',
  '/reports': 'menu:reports',
  '/tools': 'menu:tools',
  '/users': 'menu:system-settings', // the user list lives in the system settings
  '/system-settings': 'menu:system-settings',
}

function ProtectedRoute({ children }: { children: React.ReactNode }) {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated)
  if (!isAuthenticated) {
    return <Navigate to="/login" replace />
  }
  return <>{children}</>
}

// Menu permission guard
function MenuGuard({ children }: { children: React.ReactNode }) {
  const { t } = useTranslation()
  const location = useLocation()

  // Get the base path (for nested routes like /hr/*)
  const basePath = '/' + location.pathname.split('/')[1]
  const menuCode = routeMenuMap[basePath] || routeMenuMap[location.pathname]

  // Evaluated inside the selector so the guard re-renders when menus/user change
  // (hasMenu itself is a stable function). hasMenu already grants admin everything.
  const allowed = useAuthStore((s) => !menuCode || s.hasMenu(menuCode))

  // Check menu permission
  if (!allowed) {
    return (
      <Box sx={{ p: 4, textAlign: 'center' }}>
        <Typography variant="h5" color="error">
          {t('common.error.noAccess')}
        </Typography>
        <Typography variant="body1" color="text.secondary" sx={{ mt: 1 }}>
          {t('common.error.noAccessDetail')}
        </Typography>
      </Box>
    )
  }

  return <>{children}</>
}

// The recruitment AI settings (recruit:settings); the menu entry is only listed for who holds the permission, this keeps
// the address from opening for the others.
function RecruitSettingsGuard() {
  const { t } = useTranslation()
  const allowed = useAuthStore((s) => s.hasPermission('recruit:settings'))
  if (!allowed) {
    return (
      <Box sx={{ p: 4, textAlign: 'center' }}>
        <Typography variant="h5" color="error">{t('common.error.noAccess')}</Typography>
        <Typography variant="body1" color="text.secondary" sx={{ mt: 1 }}>{t('common.error.noAccessDetail')}</Typography>
      </Box>
    )
  }
  return <RecruitSettingsPage />
}

// The settlement page (settlement:view): the menu entry is only listed for who holds it, this keeps the address from
// opening for the others.
function SettlementGuard() {
  const { t } = useTranslation()
  const allowed = useAuthStore((s) => s.hasPermission('settlement:view'))
  if (!allowed) {
    return (
      <Box sx={{ p: 4, textAlign: 'center' }}>
        <Typography variant="h5" color="error">{t('common.error.noAccess')}</Typography>
        <Typography variant="body1" color="text.secondary" sx={{ mt: 1 }}>{t('common.error.noAccessDetail')}</Typography>
      </Box>
    )
  }
  return <SettlementPage />
}

export function AppRouter() {
  return (
    <BrowserRouter>
      <Suspense fallback={<PageFallback />}>
        <Routes>
          <Route
            path="/login"
            element={
              <AuthLayout>
                <Login />
              </AuthLayout>
            }
          />
          <Route
            path="/activate/:token"
            element={
              <AuthLayout>
                <ActivatePage />
              </AuthLayout>
            }
          />
          {/* Pages opened from a link, with no login: the token in the path is the authorisation. */}
          <Route path="/public/interview-feedback/:token" element={<InterviewFeedbackPage />} />
          {/* The offer link a candidate opens: no login, no menu. */}
          <Route path="/public/offer/:token" element={<OfferPublicPage />} />
          {/* The written exam a candidate answers by its link: no login, no menu. */}
          <Route path="/public/exam/:token" element={<ExamPage />} />
          <Route
            path="/"
            element={
              <ProtectedRoute>
                <MainLayout />
              </ProtectedRoute>
            }
          >
            <Route index element={<MenuGuard><Dashboard /></MenuGuard>} />
            <Route path="departments" element={<MenuGuard><DepartmentsPage /></MenuGuard>} />
            <Route path="employees" element={<MenuGuard><EmployeeListPage /></MenuGuard>} />
            {/* 员工同步是员工管理的子视图（wecom:sync-employees）；部门同步在 系统设置 → 企业微信（wecom:sync-departments） */}
            <Route path="employees/wecom-sync" element={<MenuGuard><SyncReviewPage /></MenuGuard>} />
            <Route path="projects" element={<MenuGuard><Outlet /></MenuGuard>}>
              <Route index element={<ProjectListPage />} />
              {/* Clients are the upstream of projects, so they live here and share menu:projects. */}
              <Route path="clients" element={<ClientListPage />} />
            </Route>
            <Route path="allocation" element={<MenuGuard><Outlet /></MenuGuard>}>
              <Route index element={<AllocationListPage />} />
              <Route path="changes" element={<AllocationChangeLogPage />} />
            </Route>
            <Route path="hr" element={<MenuGuard><Outlet /></MenuGuard>}>
              <Route path="overview" element={<RecruitReportPage />} />
              <Route index element={<Navigate to="candidates" replace />} />
              <Route path="candidates" element={<CandidateListPage />} />
              <Route path="kanban" element={<KanbanPage />} />
              <Route path="calendar" element={<InterviewCalendarPage />} />
              <Route path="trash" element={<TrashPage />} />
              <Route path="pool" element={<TalentPoolPage />} />
              <Route path="archive" element={<ResumeArchivePage />} />
              <Route path="jobs" element={<JobListPage />} />
              <Route path="teams" element={<ProjectTeamListPage />} />
              <Route path="settings" element={<RecruitSettingsGuard />} />
              <Route path="onboarding" element={<OnboardingOverviewPage />} />
            </Route>
            <Route path="assets" element={<MenuGuard><Outlet /></MenuGuard>}>
              <Route index element={<AssetListPage />} />
              <Route path="list" element={<AssetListPage />} />
              <Route path="report" element={<AssetReportPage />} />
            </Route>
            <Route path="tools" element={<MenuGuard><Outlet /></MenuGuard>}>
              <Route index element={<ToolboxPage />} />
              <Route path="invoice" element={<InvoiceToolPage />} />
            </Route>
            <Route path="reports" element={<MenuGuard><Outlet /></MenuGuard>}>
              <Route index element={<Navigate to="employee-allocation" replace />} />
              <Route path="employee-allocation" element={<EmployeeAllocationReport />} />
              <Route path="bench-overload" element={<BenchOverloadReport />} />
              <Route path="client-manmonth" element={<ClientManmonthReport />} />
              <Route path="project-summary" element={<ProjectSummaryReport />} />
              <Route path="project-churn" element={<ProjectChurnReport />} />
              <Route path="certification-coverage" element={<CertificationCoverageReport />} />
              <Route path="department-summary" element={<DepartmentSummaryReport />} />
              <Route path="headcount-structure" element={<HeadcountStructureReport />} />
              <Route path="monthly-trend" element={<MonthlyTrendReport />} />
              {/* The settlement is a report of its own but only for whoever holds settlement:view. */}
              <Route path="settlement" element={<SettlementGuard />} />
            </Route>
            <Route path="users" element={<MenuGuard><UserListPage /></MenuGuard>} />
            <Route path="settings" element={<PersonalSettingsPage />} />
            <Route path="wecom-bind-callback" element={<WeComBindCallbackPage />} />
            <Route path="system-settings" element={<MenuGuard><SystemSettingsPage /></MenuGuard>} />
          </Route>
        </Routes>
      </Suspense>
    </BrowserRouter>
  )
}
