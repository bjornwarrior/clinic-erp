import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { ProtectedRoute } from './components/PermissionGuard'
import { AuthProvider } from './contexts/AuthContext'
import { ThemeProvider } from './contexts/ThemeContext'
import { DashboardLayout } from './layouts/DashboardLayout'
import { LoginPage } from './modules/auth/LoginPage'
import { DashboardPage } from './modules/dashboard/DashboardPage'
import { RoleFormPage } from './modules/iam/RoleFormPage'
import { RolesListPage } from './modules/iam/RolesListPage'
import { UsersListPage } from './modules/iam/UsersListPage'
import { generatedRoutes } from './routes/generatedRoutes'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
})

export function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <AuthProvider>
          <BrowserRouter>
            <Routes>
              <Route path="/login" element={<LoginPage />} />
              <Route
                path="/"
                element={
                  <ProtectedRoute>
                    <DashboardLayout>
                      <DashboardPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/iam/roles"
                element={
                  <ProtectedRoute permission="iam:role:read">
                    <DashboardLayout>
                      <RolesListPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/iam/roles/create"
                element={
                  <ProtectedRoute permission="iam:role:create">
                    <DashboardLayout>
                      <RoleFormPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/iam/roles/:id/edit"
                element={
                  <ProtectedRoute permission="iam:role:update">
                    <DashboardLayout>
                      <RoleFormPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/iam/users"
                element={
                  <ProtectedRoute permission="iam:user:read">
                    <DashboardLayout>
                      <UsersListPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              {generatedRoutes.map((route) => (
                <Route
                  key={route.path}
                  path={route.path}
                  element={
                    <ProtectedRoute permission={route.permission}>
                      <DashboardLayout>{route.element}</DashboardLayout>
                    </ProtectedRoute>
                  }
                />
              ))}
              <Route path="*" element={<Navigate to="/" replace />} />
            </Routes>
          </BrowserRouter>
        </AuthProvider>
      </ThemeProvider>
    </QueryClientProvider>
  )
}

export default App
