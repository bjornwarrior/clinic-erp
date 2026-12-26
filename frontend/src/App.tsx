import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { useAuth } from './contexts/auth-context'
import { ProtectedRoute } from './components/PermissionGuard'
import { ToastProvider } from './components/ui/ToastProvider'
import { AuthProvider } from './contexts/AuthContext'
import { ThemeProvider } from './contexts/ThemeContext'
import { DashboardLayout } from './layouts/DashboardLayout'
import { LoginPage } from './modules/auth/LoginPage'
import {
  IngredientWorkspace,
  MembershipListPage,
  MembershipWorkspace,
  PackageListPage,
  PackageWorkspace,
  ProductListPage,
  ProductWorkspace,
  TreatmentListPage,
  TreatmentWorkspace,
} from './modules/catalog'
import {
  AttendanceAuditLogsPage,
  AttendanceClockPage,
  AttendanceCorrectionsPage,
  AttendanceDailyPage,
  AttendanceLeavesPage,
  AttendanceLogsPage,
  AttendanceMasterPage,
  AttendanceMonthlyPage,
  AttendancePermitsPage,
  AttendanceSchedulesPage,
} from './modules/attendance'
import { EmployeeDirectoryPage, MasterHRPage, MedicalCompliancePage } from './modules/hr'
import {
  InventoryAuditLogsPage,
  InventoryBatchesPage,
  InventoryMovementsPage,
  InventoryOpnamePage,
  InventoryStocksPage,
  InventoryTransfersPage,
  InventoryValuationPage,
  ItemRequestsPage,
  ItemRequestTriagePage,
} from './modules/inventory'
import { DeliveryShipmentsPage, DeliveryAuditLogsPage } from './modules/delivery'
import {
  ClinicalWasteLogsPage,
  EmptyContainerReconciliationsPage,
  StockWriteOffsPage,
  WasteAuditLogsPage,
  WasteManifestsPage,
} from './modules/waste'
import { SupplyChainLineagePage } from './modules/supplychain'
import { DashboardPage } from './modules/dashboard/DashboardPage'
import {
  DebitNotesPage,
  GoodsReceiptsPage,
  PurchaseOrdersPage,
  PurchaseRequestsPage,
  PurchasingAuditLogsPage,
  VendorBillsPage,
  VendorDiscountsPage,
} from './modules/purchasing'
import { DocumentPendingSignaturesPage, DocumentTemplatesPage, PublicVerifyPage } from './modules/documents'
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

function HomeRoute() {
  const { user } = useAuth()
  if (user?.profile.user_type === 'EXTERNAL') {
    return <Navigate to="/documents/pending-signatures" replace />
  }
  return <DashboardPage />
}

export function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <ToastProvider>
        <AuthProvider>
          <BrowserRouter>
            <Routes>
              <Route path="/login" element={<LoginPage />} />
              <Route path="/verify/doc/:token" element={<PublicVerifyPage />} />
              <Route
                path="/settings/document-templates"
                element={
                  <ProtectedRoute permission="documents:template:read">
                    <DashboardLayout>
                      <DocumentTemplatesPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/documents/pending-signatures"
                element={
                  <ProtectedRoute>
                    <DashboardLayout>
                      <DocumentPendingSignaturesPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/"
                element={
                  <ProtectedRoute>
                    <DashboardLayout>
                      <HomeRoute />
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

              {/* HR & Attendance (Sprint 2) */}
              <Route
                path="/hr/employees"
                element={
                  <ProtectedRoute permission="hr:employee:read">
                    <DashboardLayout>
                      <EmployeeDirectoryPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/hr/medical-compliance"
                element={
                  <ProtectedRoute permission="hr:medical:read">
                    <DashboardLayout>
                      <MedicalCompliancePage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              {/* Attendance & Time Management */}
              <Route
                path="/attendance/clock"
                element={
                  <ProtectedRoute permission="attendance:self:read">
                    <DashboardLayout>
                      <AttendanceClockPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/attendance/daily"
                element={
                  <ProtectedRoute permission="attendance:self:read">
                    <DashboardLayout>
                      <AttendanceDailyPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/attendance/monthly"
                element={
                  <ProtectedRoute permission="attendance:monthly:read">
                    <DashboardLayout>
                      <AttendanceMonthlyPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/attendance/logs"
                element={
                  <ProtectedRoute permission="attendance:self:read">
                    <DashboardLayout>
                      <AttendanceLogsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/attendance/schedules"
                element={
                  <ProtectedRoute permission="attendance:self:read">
                    <DashboardLayout>
                      <AttendanceSchedulesPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/attendance/leaves"
                element={
                  <ProtectedRoute permission="attendance:self:read">
                    <DashboardLayout>
                      <AttendanceLeavesPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/attendance/permits"
                element={
                  <ProtectedRoute permission="attendance:self:read">
                    <DashboardLayout>
                      <AttendancePermitsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/attendance/corrections"
                element={
                  <ProtectedRoute permission="attendance:correction:request">
                    <DashboardLayout>
                      <AttendanceCorrectionsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/attendance/master"
                element={
                  <ProtectedRoute permission="attendance:self:read">
                    <DashboardLayout>
                      <AttendanceMasterPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/attendance/audit-logs"
                element={
                  <ProtectedRoute permission="attendance:audit:read">
                    <DashboardLayout>
                      <AttendanceAuditLogsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />

              <Route
                path="/hr/master"
                element={
                  <ProtectedRoute permission="hr:organization:read">
                    <DashboardLayout>
                      <MasterHRPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              {generatedRoutes
                .filter(
                  (route) =>
                    ![
                      '/master/products',
                      '/master/ingredients',
                      '/master/treatments',
                      '/master/packages',
                      '/master/memberships',
                    ].includes(route.path),
                )
                .map((route) => (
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
              <Route
                path="/master/products"
                element={
                  <ProtectedRoute permission="master:product:read">
                    <DashboardLayout>
                      <ProductListPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/master/ingredients"
                element={
                  <ProtectedRoute permission="master:ingredient:read">
                    <DashboardLayout>
                      <ProductListPage initialFilter="ingredients" />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/master/products/new"
                element={
                  <ProtectedRoute permission="master:product:create">
                    <DashboardLayout>
                      <ProductWorkspace />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/master/products/:id"
                element={
                  <ProtectedRoute permission="master:product:read">
                    <DashboardLayout>
                      <ProductWorkspace />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/master/ingredients/new"
                element={
                  <ProtectedRoute permission="master:ingredient:create">
                    <DashboardLayout>
                      <IngredientWorkspace />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/master/ingredients/:id"
                element={
                  <ProtectedRoute permission="master:ingredient:read">
                    <DashboardLayout>
                      <IngredientWorkspace />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/master/treatments"
                element={
                  <ProtectedRoute permission="master:treatment:read">
                    <DashboardLayout>
                      <TreatmentListPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/master/treatments/new"
                element={
                  <ProtectedRoute permission="master:treatment:create">
                    <DashboardLayout>
                      <TreatmentWorkspace />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/master/treatments/:id"
                element={
                  <ProtectedRoute permission="master:treatment:read">
                    <DashboardLayout>
                      <TreatmentWorkspace />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/master/packages"
                element={
                  <ProtectedRoute permission="master:package:read">
                    <DashboardLayout>
                      <PackageListPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/master/packages/new"
                element={
                  <ProtectedRoute permission="master:package:create">
                    <DashboardLayout>
                      <PackageWorkspace />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/master/packages/:id"
                element={
                  <ProtectedRoute permission="master:package:read">
                    <DashboardLayout>
                      <PackageWorkspace />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/master/memberships"
                element={
                  <ProtectedRoute permission="master:membership:read">
                    <DashboardLayout>
                      <MembershipListPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/master/memberships/new"
                element={
                  <ProtectedRoute permission="master:membership:create">
                    <DashboardLayout>
                      <MembershipWorkspace />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/master/memberships/:id"
                element={
                  <ProtectedRoute permission="master:membership:read">
                    <DashboardLayout>
                      <MembershipWorkspace />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/inventory/stocks"
                element={
                  <ProtectedRoute permission="inventory:stock:read">
                    <DashboardLayout>
                      <InventoryStocksPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/inventory/batches"
                element={
                  <ProtectedRoute permission="inventory:batch:read">
                    <DashboardLayout>
                      <InventoryBatchesPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/inventory/movements"
                element={
                  <ProtectedRoute permission="inventory:movement:read">
                    <DashboardLayout>
                      <InventoryMovementsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/inventory/item-requests"
                element={
                  <ProtectedRoute permission="inventory:item_request:read">
                    <DashboardLayout>
                      <ItemRequestsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/inventory/item-requests/triage"
                element={
                  <ProtectedRoute permission="inventory:item_request:triage">
                    <DashboardLayout>
                      <ItemRequestTriagePage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/inventory/transfers"
                element={
                  <ProtectedRoute permission="inventory:transfer:read">
                    <DashboardLayout>
                      <InventoryTransfersPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/inventory/opname"
                element={
                  <ProtectedRoute permission="inventory:opname:manage">
                    <DashboardLayout>
                      <InventoryOpnamePage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/inventory/valuation"
                element={
                  <ProtectedRoute permission="inventory:valuation:read">
                    <DashboardLayout>
                      <InventoryValuationPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/inventory/audit-logs"
                element={
                  <ProtectedRoute permission="inventory:audit:read">
                    <DashboardLayout>
                      <InventoryAuditLogsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/purchasing/requests"
                element={
                  <ProtectedRoute permission="purchasing:request:read">
                    <DashboardLayout>
                      <PurchaseRequestsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/purchasing/orders"
                element={
                  <ProtectedRoute permission="purchasing:order:read">
                    <DashboardLayout>
                      <PurchaseOrdersPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/purchasing/receipts"
                element={
                  <ProtectedRoute permission="purchasing:receipt:read">
                    <DashboardLayout>
                      <GoodsReceiptsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/purchasing/bills"
                element={
                  <ProtectedRoute permission="purchasing:bill:read">
                    <DashboardLayout>
                      <VendorBillsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/purchasing/returns"
                element={
                  <ProtectedRoute permission="purchasing:return:read">
                    <DashboardLayout>
                      <DebitNotesPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/purchasing/discounts"
                element={
                  <ProtectedRoute permission="purchasing:discount:read">
                    <DashboardLayout>
                      <VendorDiscountsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/purchasing/audit-logs"
                element={
                  <ProtectedRoute permission="purchasing:audit:read">
                    <DashboardLayout>
                      <PurchasingAuditLogsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/logistics/shipments"
                element={
                  <ProtectedRoute permission="delivery:shipment:read">
                    <DashboardLayout>
                      <DeliveryShipmentsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/delivery/shipments"
                element={
                  <ProtectedRoute permission="delivery:shipment:read">
                    <DashboardLayout>
                      <DeliveryShipmentsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/logistics/audit-logs"
                element={
                  <ProtectedRoute permission="delivery:audit:read">
                    <DashboardLayout>
                      <DeliveryAuditLogsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/supply-chain/lineage"
                element={
                  <ProtectedRoute permission="supply_chain:lineage:read">
                    <DashboardLayout>
                      <SupplyChainLineagePage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/purchasing/three-way-matching"
                element={
                  <ProtectedRoute permission="supply_chain:lineage:read">
                    <DashboardLayout>
                      <SupplyChainLineagePage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/waste/write-offs"
                element={
                  <ProtectedRoute permission="waste:write_off:read">
                    <DashboardLayout>
                      <StockWriteOffsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/waste/tps-logs"
                element={
                  <ProtectedRoute permission="waste:log:read">
                    <DashboardLayout>
                      <ClinicalWasteLogsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/waste/manifests"
                element={
                  <ProtectedRoute permission="waste:manifest:read">
                    <DashboardLayout>
                      <WasteManifestsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/waste/reconciliations"
                element={
                  <ProtectedRoute permission="waste:reconciliation:read">
                    <DashboardLayout>
                      <EmptyContainerReconciliationsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route
                path="/waste/audit-logs"
                element={
                  <ProtectedRoute permission="waste:audit:read">
                    <DashboardLayout>
                      <WasteAuditLogsPage />
                    </DashboardLayout>
                  </ProtectedRoute>
                }
              />
              <Route path="*" element={<Navigate to="/" replace />} />
            </Routes>
          </BrowserRouter>
        </AuthProvider>
        </ToastProvider>
      </ThemeProvider>
    </QueryClientProvider>
  )
}

export default App
