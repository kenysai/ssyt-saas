import { BrowserRouter, Routes, Route, Navigate, Outlet, useLocation } from 'react-router-dom'
import { MainLayout } from '@/layouts/MainLayout'
import { AuthLayout } from '@/layouts/AuthLayout'
import { PublicLayout } from '@/layouts/PublicLayout'
import { Dashboard } from '@/pages/Dashboard'
import { Login } from '@/pages/Login'
import { OfferLinkPage } from '@/modules/public/pages/OfferLinkPage'
import { InterviewFeedbackPage } from '@/modules/public/pages/InterviewFeedbackPage'
import { ExamPage } from '@/modules/public/pages/ExamPage'
import { PersonalSettingsPage, SystemSettingsPage } from '@/pages/SettingsPage'
import { WeComBindCallbackPage } from '@/pages/WeComBindCallbackPage'
import { SyncReviewPage } from '@/modules/wecom/pages/SyncReviewPage'
import { DepartmentTreePage } from '@/modules/organization/pages/DepartmentTreePage'
import { EmployeeListPage } from '@/modules/employee/pages/EmployeeListPage'
import { ProjectListPage } from '@/modules/project/pages/ProjectListPage'
import { AllocationListPage } from '@/modules/allocation/pages/AllocationListPage'
import { HRSummaryPage } from '@/modules/hr/pages/HRSummaryPage'
import { JobListPage } from '@/modules/hr/pages/JobListPage'
import { CandidateListPage } from '@/modules/hr/pages/CandidateListPage'
import { CandidateKanbanPage } from '@/modules/hr/pages/CandidateKanbanPage'
import { ReportDashboardPage } from '@/modules/report/pages/ReportDashboardPage'
import { EmployeeAllocationReport } from '@/modules/report/pages/EmployeeAllocationReport'
import { ProjectSummaryReport } from '@/modules/report/pages/ProjectSummaryReport'
import { DepartmentSummaryReport } from '@/modules/report/pages/DepartmentSummaryReport'
import { RecruitmentFunnelReport } from '@/modules/report/pages/RecruitmentFunnelReport'
import { MonthlyTrendReport } from '@/modules/report/pages/MonthlyTrendReport'
import { UserListPage } from '@/modules/user/pages/UserListPage'
import { AssetListPage } from '@/modules/asset/pages/AssetListPage'
import { AssetReportPage } from '@/modules/asset/pages/AssetReportPage'
import { useAuthStore } from '@/store/authStore'
import { useTranslation } from 'react-i18next'
import { Box, Typography } from '@mui/material'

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
  '/users': 'menu:users',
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

export function AppRouter() {
  return (
    <BrowserRouter>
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
          path="/public/offer/:token"
          element={
            <PublicLayout>
              <OfferLinkPage />
            </PublicLayout>
          }
        />
        <Route
          path="/public/interview-feedback/:token"
          element={
            <PublicLayout>
              <InterviewFeedbackPage />
            </PublicLayout>
          }
        />
        <Route
          path="/public/exam/:token"
          element={
            <PublicLayout>
              <ExamPage />
            </PublicLayout>
          }
        />
        <Route
          path="/"
          element={
            <ProtectedRoute>
              <MainLayout />
            </ProtectedRoute>
          }
        >
          <Route index element={<MenuGuard><Dashboard /></MenuGuard>} />
          <Route path="departments" element={<MenuGuard><DepartmentTreePage /></MenuGuard>} />
          <Route path="employees" element={<MenuGuard><EmployeeListPage /></MenuGuard>} />
          {/* 企业微信同步作为员工管理的子视图，入口在员工列表页，wecom:sync 权限门控 */}
          <Route path="employees/wecom-sync" element={<MenuGuard><SyncReviewPage /></MenuGuard>} />
          <Route path="projects" element={<MenuGuard><ProjectListPage /></MenuGuard>} />
          <Route path="allocation" element={<MenuGuard><AllocationListPage /></MenuGuard>} />
          <Route path="hr" element={<MenuGuard><Outlet /></MenuGuard>}>
            <Route index element={<HRSummaryPage />} />
            <Route path="jobs" element={<JobListPage />} />
            <Route path="candidates" element={<CandidateListPage />} />
            <Route path="candidates/kanban" element={<CandidateKanbanPage />} />
          </Route>
          <Route path="assets" element={<MenuGuard><Outlet /></MenuGuard>}>
            <Route index element={<AssetListPage />} />
            <Route path="list" element={<AssetListPage />} />
            <Route path="report" element={<AssetReportPage />} />
          </Route>
          <Route path="reports" element={<MenuGuard><Outlet /></MenuGuard>}>
            <Route index element={<ReportDashboardPage />} />
            <Route path="employee-allocation" element={<EmployeeAllocationReport />} />
            <Route path="project-summary" element={<ProjectSummaryReport />} />
            <Route path="department-summary" element={<DepartmentSummaryReport />} />
            <Route path="recruitment-funnel" element={<RecruitmentFunnelReport />} />
            <Route path="monthly-trend" element={<MonthlyTrendReport />} />
          </Route>
          <Route path="users" element={<MenuGuard><UserListPage /></MenuGuard>} />
          <Route path="settings" element={<PersonalSettingsPage />} />
          <Route path="wecom-bind-callback" element={<WeComBindCallbackPage />} />
          <Route path="system-settings" element={<MenuGuard><SystemSettingsPage /></MenuGuard>} />
        </Route>
      </Routes>
    </BrowserRouter>
  )
}
